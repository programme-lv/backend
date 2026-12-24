package srvc

import "testing"

func TestMemoryLimitIsInMebibytes(t *testing.T) {
	task := Task{MemLimMegabytes: 256}
	if got := task.MemoryKiB(); got != 262144 {
		t.Fatalf("256 MiB = %d KiB, want 262144", got)
	}
}
