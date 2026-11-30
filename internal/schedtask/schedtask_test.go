package schedtask

import "testing"

func TestSignedInUsersMayStartTheTaskAndDoNothingElse(t *testing.T) {
	tests := []struct {
		name, sddl, want string
		changed          bool
	}{
		{
			name:    "the installer's task",
			sddl:    "D:(A;;FA;;;BA)(A;;FA;;;SY)",
			want:    "D:(A;;FA;;;BA)(A;;FA;;;SY)(A;;GRGX;;;IU)",
			changed: true,
		},
		{
			name:    "flags, an owner and an audit list",
			sddl:    "O:BAG:SYD:AI(A;;FA;;;BA)(A;;FA;;;SY)S:(AU;FA;FA;;;WD)",
			want:    "O:BAG:SYD:AI(A;;FA;;;BA)(A;;FA;;;SY)(A;;GRGX;;;IU)S:(AU;FA;FA;;;WD)",
			changed: true,
		},
		{
			name: "already open to them",
			sddl: "D:(A;;FA;;;BA)(A;;0x1200a9;;;IU)",
			want: "D:(A;;FA;;;BA)(A;;0x1200a9;;;IU)",
		},
		{
			name: "named by their SID",
			sddl: "D:(A;;FA;;;SY)(A;;GRGX;;;S-1-5-4)",
			want: "D:(A;;FA;;;SY)(A;;GRGX;;;S-1-5-4)",
		},
		{
			name: "kept from them by an administrator",
			sddl: "D:(D;;FA;;;IU)(A;;FA;;;BA)",
			want: "D:(D;;FA;;;IU)(A;;FA;;;BA)",
		},
		{
			name: "no list at all lets everyone in",
			sddl: "O:BAG:SY",
			want: "O:BAG:SY",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, changed := withSignedIn(tt.sddl)
			if got != tt.want || changed != tt.changed {
				t.Errorf("withSignedIn(%q) = %q, %v; want %q, %v", tt.sddl, got, changed, tt.want, tt.changed)
			}
		})
	}
}
