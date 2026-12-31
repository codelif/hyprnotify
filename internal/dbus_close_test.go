package internal

import (
	"slices"
	"testing"
)

// fakeHypr records the dismiss calls that would have gone to Hyprland.
type fakeHypr struct{ dismissed []int }

func (f *fakeHypr) SendNotification(*Notification) {}
func (f *fakeHypr) DismissNotify(last int)         { f.dismissed = append(f.dismissed, last) }

func TestCloseNotificationRange(t *testing.T) {
	// High ids, so close goroutines left over from other tests cannot touch them.
	const oldest, newest uint32 = 1001, 1003

	for _, tt := range []struct {
		name          string
		current, id   uint32
		wantDismissed []int
		wantClosed    []uint32
	}{
		{"id 0", newest, 0, nil, nil},
		{"nothing sent yet", 0, 1, nil, nil},
		{"id greater than current", newest, newest + 1, nil, nil},
		{"newest id", newest, newest, []int{1}, []uint32{newest}},
		{"old id", newest, oldest, []int{3}, []uint32{oldest, 1002, newest}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			// open is the test's own view; ongoing is what the code under test uses.
			open := map[uint32]chan uint32{}
			ongoing := map[uint32]chan uint32{}
			for id := oldest; id <= tt.current; id++ {
				open[id] = make(chan uint32, 1)
				ongoing[id] = open[id]
			}
			fake := &fakeHypr{}

			notifState.Lock()
			oldNotifier, oldCurrent, oldOngoing := notifier, current_id, ongoing_notifications
			notifier, current_id, ongoing_notifications = fake, tt.current, ongoing
			notifState.Unlock()
			t.Cleanup(func() {
				notifState.Lock()
				defer notifState.Unlock()
				notifier, current_id, ongoing_notifications = oldNotifier, oldCurrent, oldOngoing
			})

			if err := DBusNotify(PACKAGE).CloseNotification(tt.id); err != nil {
				t.Fatal(err)
			}

			if !slices.Equal(fake.dismissed, tt.wantDismissed) {
				t.Errorf("DismissNotify calls = %v, want %v", fake.dismissed, tt.wantDismissed)
			}
			var closed []uint32
			for id := oldest; id <= newest; id++ {
				select {
				case reason := <-open[id]:
					if reason != 3 {
						t.Errorf("id %d: close reason = %d, want 3", id, reason)
					}
					closed = append(closed, id)
				default:
				}
			}
			if !slices.Equal(closed, tt.wantClosed) {
				t.Errorf("closed ids = %v, want %v", closed, tt.wantClosed)
			}
		})
	}
}