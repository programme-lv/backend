package srvc

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/programme-lv/backend/common/srvcerror"
	"github.com/programme-lv/backend/modules/exec"
	"github.com/programme-lv/backend/modules/subm/domain"
)

func TestConstructExecEnqueueTestsUsesExampleContent(t *testing.T) {
	eval := domain.Eval{Tests: []domain.Test{
		{InpSha256: "input-hash", AnsSha256: "answer-hash"},
		{Example: true, Input: "1 2\n", Answer: "3\n"},
	}}
	getURL := func(_ context.Context, sha string) (string, srvcerror.E) {
		return "https://files/" + sha, nil
	}

	tests := constructExecEnqueueTests(context.Background(), eval, getURL)

	assert.Len(t, tests, 2)
	assert.Equal(t, "input-hash", *tests[0].InSha256)
	assert.Nil(t, tests[0].InContent)
	assert.Equal(t, "1 2\n", *tests[1].InContent)
	assert.Equal(t, "3\n", *tests[1].AnsContent)
	assert.Nil(t, tests[1].InSha256)
}

func TestApplyExecEventTesterUnavailable(t *testing.T) {
	msg := "testētājs nav pieejams"

	eval := applyExecEventToEval(domain.Eval{}, exec.TesterUnavailable{ErrorMsg: &msg})

	assert.Equal(t, domain.EvalStageFinished, eval.Stage)
	if assert.NotNil(t, eval.Error) {
		assert.Equal(t, domain.ErrorTypeTesterUnavailable, eval.Error.Type)
		assert.Equal(t, msg, *eval.Error.Message)
	}
}

func TestApplyTestResultInteractivePartial(t *testing.T) {
	interactor := "interactor.cpp"
	eval := domain.Eval{
		Interactor: &interactor,
		CpuLimMs:   1000,
		MemLimKiB:  262144,
	}
	test := domain.Test{}

	applyTestResult(&test, eval,
		&exec.RunData{ExitCode: 0, CpuMs: 10, MemKiB: 1024, StdErr: "debug output"},
		&exec.RunData{ExitCode: 90},
	)

	assert.Equal(t, 40, test.Score)
	assert.False(t, test.Ac)
	assert.False(t, test.Wa)
	assert.False(t, test.Re)
}

func TestApplyTestResultInteractiveZero(t *testing.T) {
	interactor := "interactor.cpp"
	eval := domain.Eval{
		Interactor: &interactor,
		CpuLimMs:   1000,
		MemLimKiB:  262144,
	}
	test := domain.Test{}

	applyTestResult(&test, eval,
		&exec.RunData{ExitCode: 0, CpuMs: 10, MemKiB: 1024},
		&exec.RunData{ExitCode: 50},
	)

	assert.Equal(t, 0, test.Score)
	assert.True(t, test.Wa)
}

func TestApplyTestResultSimpleGroupFailure(t *testing.T) {
	eval := domain.Eval{
		CpuLimMs:  1000,
		MemLimKiB: 262144,
	}
	test := domain.Test{}

	applyTestResult(&test, eval,
		&exec.RunData{ExitCode: 0, CpuMs: 10, MemKiB: 1024},
		&exec.RunData{ExitCode: 1},
	)

	assert.Equal(t, 0, test.Score)
	assert.True(t, test.Wa)
}

func TestApplyTestResultCheckerPartial(t *testing.T) {
	eval := domain.Eval{CpuLimMs: 1000, MemLimKiB: 262144}
	subm := &exec.RunData{CpuMs: 5, MemKiB: 1000}

	half := domain.Test{}
	applyTestResult(&half, eval, subm, &exec.RunData{ExitCode: 100})
	assert.Equal(t, 50, half.Score)
	assert.False(t, half.Ac)
	assert.False(t, half.Wa)

	for _, code := range []int64{1, 2, 3, 8, 50} {
		wrong := domain.Test{}
		applyTestResult(&wrong, eval, subm, &exec.RunData{ExitCode: code})
		assert.True(t, wrong.Wa, "exit code %d", code)
		assert.Zero(t, wrong.Score)
	}
}

func TestVerdictPercent(t *testing.T) {
	assert.Equal(t, 0, verdictPercent(nil))
	assert.Equal(t, 100, verdictPercent(&exec.RunData{ExitCode: 0}))
	assert.Equal(t, 0, verdictPercent(&exec.RunData{ExitCode: 50}))
	assert.Equal(t, 40, verdictPercent(&exec.RunData{ExitCode: 90}))
	assert.Equal(t, 100, verdictPercent(&exec.RunData{ExitCode: 150}))
	assert.Equal(t, 0, verdictPercent(&exec.RunData{ExitCode: 1}))
	assert.Equal(t, 0, verdictPercent(&exec.RunData{ExitCode: 151}))
}
