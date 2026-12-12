package theme

import (
	"testing"

	"github.com/cozybadgerde/cress/internal/output"
)

func TestRecoverInstallRequiresLockedSite(t *testing.T) {
	err := RecoverInstall(output.LockedSite{})
	if err == nil || err.Error() != "theme recovery requires the site writer lock" {
		t.Fatalf("RecoverInstall() error = %v", err)
	}
}

func TestClassifyRecovery(t *testing.T) {
	previous := installIdentity{Device: "1", Inode: 1, Digest: "previous"}
	replacement := installIdentity{Device: "1", Inode: 2, Digest: "replacement"}
	other := installIdentity{Device: "1", Inode: 3, Digest: "other"}
	record := installRecord{Version: installRecordVersion, Name: "custom", Previous: previous, Replacement: replacement}
	committed := record
	committed.Version = committedInstallRecordVersion
	committed.Phase = installPhaseCommitted

	tests := []struct {
		name  string
		state recoveryState
		want  recoveryPlan
		err   string
	}{
		{
			name:  "previous theme still in place",
			state: recoveryState{record: record, current: previous},
			want:  recoveryPlan{restore: keepCurrentTheme},
		},
		{
			name:  "previous theme in place with verified stage",
			state: recoveryState{record: record, current: previous, stage: replacement},
			want:  recoveryPlan{restore: keepCurrentTheme, removeStage: true},
		},
		{
			name:  "previous theme moved aside",
			state: recoveryState{record: record, backup: previous, stage: replacement},
			want:  recoveryPlan{restore: restoreBackupTheme, removeStage: true},
		},
		{
			name:  "replacement installed before commit",
			state: recoveryState{record: record, current: replacement, backup: previous},
			want:  recoveryPlan{restore: replaceWithBackupTheme, removeStage: true},
		},
		{
			name:  "pending commit record",
			state: recoveryState{record: record, next: committed, hasNext: true, current: replacement, backup: previous},
			want:  recoveryPlan{removeNext: true, restore: replaceWithBackupTheme, removeStage: true},
		},
		{
			name:  "committed with backup",
			state: recoveryState{record: committed, current: replacement, backup: previous},
			want:  recoveryPlan{committed: true, removeBackup: true},
		},
		{
			name:  "committed without backup",
			state: recoveryState{record: committed, current: replacement},
			want:  recoveryPlan{committed: true},
		},
		{
			name:  "changed stage identity",
			state: recoveryState{record: record, current: previous, stage: other},
			err:   "theme transaction directory identity changed",
		},
		{
			name:  "changed backup identity",
			state: recoveryState{record: record, backup: other},
			err:   "theme transaction directory identity changed",
		},
		{
			name:  "next record without replacement in place",
			state: recoveryState{record: record, next: committed, hasNext: true, current: previous},
			err:   "ambiguous next theme transaction record",
		},
		{
			name:  "next record for a different theme",
			state: recoveryState{record: record, next: installRecord{Version: committedInstallRecordVersion, Phase: installPhaseCommitted, Name: "other", Previous: previous, Replacement: replacement}, hasNext: true, current: replacement, backup: previous},
			err:   "ambiguous next theme transaction record",
		},
		{
			name:  "next record after commit",
			state: recoveryState{record: committed, next: committed, hasNext: true, current: replacement, backup: previous},
			err:   "ambiguous next theme transaction record",
		},
		{
			name:  "committed with stage remaining",
			state: recoveryState{record: committed, current: replacement, stage: replacement},
			err:   "ambiguous committed theme transaction",
		},
		{
			name:  "committed without replacement",
			state: recoveryState{record: committed, current: previous},
			err:   "ambiguous committed theme transaction",
		},
		{
			name:  "no theme directories",
			state: recoveryState{record: record},
			err:   "ambiguous theme transaction",
		},
		{
			name:  "replacement and stage both present",
			state: recoveryState{record: record, current: replacement, backup: previous, stage: replacement},
			err:   "ambiguous theme transaction",
		},
		{
			name:  "unknown current theme",
			state: recoveryState{record: record, current: other},
			err:   "ambiguous theme transaction",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			plan, err := classifyRecovery(test.state)
			if test.err != "" {
				if err == nil || err.Error() != test.err {
					t.Fatalf("classifyRecovery() error = %v, want %q", err, test.err)
				}
				return
			}
			if err != nil {
				t.Fatalf("classifyRecovery() error = %v", err)
			}
			if plan != test.want {
				t.Fatalf("classifyRecovery() = %+v, want %+v", plan, test.want)
			}
		})
	}
}
