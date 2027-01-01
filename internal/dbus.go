package internal

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"
)

const (
	FDN_PATH            = "/org/freedesktop/Notifications"
	FDN_IFAC            = "org.freedesktop.Notifications"
	FDN_NAME            = "org.freedesktop.Notifications"
	INTROSPECTABLE_IFAC = "org.freedesktop.DBus.Introspectable"

	FDN_SPEC_VERSION = "1.2"
	MAX_UINT32       = ^uint32(0)
)

const DBUS_XML = `<node name="` + FDN_PATH + `">
  <interface name="` + FDN_IFAC + `">

      <method name="GetCapabilities">
          <arg direction="out" name="capabilities"    type="as" />
      </method>

      <method name="Notify">
          <arg direction="in"  name="app_name"        type="s"/>
          <arg direction="in"  name="replaces_id"     type="u"/>
          <arg direction="in"  name="app_icon"        type="s"/>
          <arg direction="in"  name="summary"         type="s"/>
          <arg direction="in"  name="body"            type="s"/>
          <arg direction="in"  name="actions"         type="as"/>
          <arg direction="in"  name="hints"           type="a{sv}"/>
          <arg direction="in"  name="expire_timeout"  type="i"/>
          <arg direction="out" name="id"              type="u"/>
      </method> 

      <method name="GetServerInformation">
          <arg direction="out" name="name"            type="s"/>
          <arg direction="out" name="vendor"          type="s"/>
          <arg direction="out" name="version"         type="s"/>
          <arg direction="out" name="spec_version"    type="s"/>
      </method>

      <method name="CloseNotification">
          <arg direction="in"  name="id"              type="u"/>
      </method>

     <signal name="NotificationClosed">
          <arg name="id"         type="u"/>
          <arg name="reason"     type="u"/>
      </signal>

      <signal name="ActionInvoked">
          <arg name="id"         type="u"/>
          <arg name="action_key" type="s"/>
      </signal>
  </interface>
` + introspect.IntrospectDataString + `
</node>`

var (
	conn                        *dbus.Conn
	hyprsock                    HyprConn
	notifier                    hyprNotifier           = &hyprsock // tests swap in a fake
	ongoing_notifications       map[uint32]chan uint32 = make(map[uint32]chan uint32)
	current_id                  uint32                 = 0
	notification_padding_regexp *regexp.Regexp         = regexp.MustCompile("^\\s*|(\n)\\s*(.)")
	sound                       bool
	FixedFontSize               bool
)

// notifState guards current_id and ongoing_notifications. godbus runs every
// method call in its own goroutine, so these are accessed concurrently.
var notifState sync.Mutex

const wrapLimit = 50

type DBusNotify string

// hyprNotifier is the part of the Hyprland socket that the D-Bus methods use.
type hyprNotifier interface {
	SendNotification(nf *Notification)
	DismissNotify(last int)
}

func (n DBusNotify) GetCapabilities() ([]string, *dbus.Error) {
	cap := []string{"body"}
	return cap, nil
}

func (n DBusNotify) Notify(
	app_name string,
	replaces_id uint32,
	app_icon string,
	summary string,
	body string,
	actions []string,
	hints map[string]dbus.Variant,
	expire_timeout int32,
) (uint32, *dbus.Error) {

	if replaces_id > 0 {
		n.CloseNotification(replaces_id)
	}
	notifState.Lock()
	if current_id == MAX_UINT32 {
		current_id++
	}
	current_id++
	id := current_id
	notifState.Unlock()

	// Send Notification
	nf := NewNotification()

	parse_hints(&nf, hints)

	// Setting min-width, left alignment
	summary = fmt.Sprintf("%-60s", summary)
	if nf.icon.value == nf.icon.NOICON {
		summary += "  "
	}
	summary += "\u205F"

	if body != "" {
		nf.message = fmt.Sprintf("%s\n%s", summary, body)
	} else {
		nf.message = summary
	}

	nf.message = Wrap(nf.message, wrapLimit)

	// Using RegExp to add padding for all lines
	nf.message = notification_padding_regexp.
		ReplaceAllString(
			strings.TrimLeft(nf.message, "\n"),
			"$1\u205F $2",
		)

	if expire_timeout > 0 {
		nf.time_ms = expire_timeout
	} else if expire_timeout != -1 {
		nf.time_ms = 2147483647
	}
	notifier.SendNotification(&nf)

	if sound {
		go PlayAudio()
	}
	// ClosedNotification Signal Stuff
	flag := make(chan uint32, 1)
	notifState.Lock()
	ongoing_notifications[id] = flag
	notifState.Unlock()
	go SendCloseSignal(nf.time_ms, id, 1, flag)
	return id, nil
}

func (n DBusNotify) CloseNotification(id uint32) *dbus.Error {
	// id 0 is never a real notification; the loop below would wrap around and never end.
	if id == 0 {
		return nil
	}
	count := 0
	notifState.Lock()
	// Ids above current_id have not been handed out, so there is nothing to dismiss.
	if id > current_id {
		notifState.Unlock()
		return nil
	}
	for i := current_id; i >= id; i-- {
		flag, ok := ongoing_notifications[i]
		if ok {
			// The buffer holds one pending close; if it is full, a close is already queued.
			select {
			case flag <- 3:
			default:
			}
		}
		count++
	}
	notifState.Unlock()

	notifier.DismissNotify(count)

	return nil
}

func (n DBusNotify) GetServerInformation() (string, string, string, string, *dbus.Error) {
	return PACKAGE, VENDOR, VERSION, FDN_SPEC_VERSION, nil
}

// emitClose sends the NotificationClosed signal. It is a variable so tests can
// replace it: conn is nil outside InitDBus.
var emitClose = func(id uint32, reason uint32) {
	conn.Emit(
		FDN_PATH,
		"org.freedesktop.Notifications.NotificationClosed",
		id,
		reason,
	)
}

func SendCloseSignal(timeout int32, id uint32, reason uint32, flag chan uint32) {
	d := time.Duration(int64(timeout)) * time.Millisecond

	tick := time.NewTicker(d)
	defer tick.Stop()

	select {
	case <-tick.C:
	case reason = <-flag:
	}
	emitClose(id, reason)

	notifState.Lock()
	delete(ongoing_notifications, id)
	notifState.Unlock()
}

func parse_hints(nf *Notification, hints map[string]dbus.Variant) {

	urgency, ok := hints["urgency"].Value().(uint8)
	if ok {
		nf.set_urgency(urgency)
	}

	if !FixedFontSize {
		font_size, ok := hints["x-hyprnotify-font-size"].Value().(int32)
		if ok && font_size >= 1 && font_size <= 255 {
			nf.font_size.value = uint8(font_size)
		}
	}

	hint_icon, ok := hints["x-hyprnotify-icon"].Value().(int32)
	if ok && hint_icon >= nf.icon.WARNING && hint_icon <= nf.icon.OK {
		nf.icon.value = hint_icon
		nf.icon.padding = ""
		nf.color.value = nf.color.DEFAULT
	}

	hint_color, ok := hints["x-hyprnotify-color"].Value().(string)
	if ok {
		hint_color = strings.TrimPrefix(hint_color, "#")
		if len(hint_color) == 6 && is_valid_hex_string(hint_color) {
			nf.color.value = nf.color.HEX(hint_color)
		}
	}
}

func InitDBus(enable_sound bool) {
	sound = enable_sound

	var err error
	conn, err = dbus.ConnectSessionBus()
	if err != nil {
		panic(err)
	}
	defer conn.Close()

	GetHyprSocket(&hyprsock)
	if sound {
		InitSpeaker()
	}

	n := DBusNotify(PACKAGE)
	conn.Export(n, FDN_PATH, FDN_IFAC)
	conn.Export(introspect.Introspectable(DBUS_XML), FDN_PATH, INTROSPECTABLE_IFAC)

	reply, err := conn.RequestName(FDN_NAME, dbus.NameFlagDoNotQueue)
	if err != nil {
		panic(err)
	}

	if reply != dbus.RequestNameReplyPrimaryOwner {
		fmt.Fprintln(os.Stderr, "name already taken")
		os.Exit(1)
	}
	select {}
}