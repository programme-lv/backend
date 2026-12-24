package class

import (
	"net/http"

	"github.com/programme-lv/backend/common/srvcerror"
)

var ErrTeacherOnly = srvcerror.New(
	"teacher_only",
	"klases var veidot tikai skolotāji",
).SetHttpStatusCode(http.StatusForbidden)

var ErrClassNotFound = srvcerror.New(
	"class_not_found",
	"klase netika atrasta",
).SetHttpStatusCode(http.StatusNotFound)

var ErrMemberNotFound = srvcerror.New(
	"class_member_not_found",
	"skolēns klasē netika atrasts",
).SetHttpStatusCode(http.StatusNotFound)

var ErrClassNameInvalid = srvcerror.New(
	"class_name_invalid",
	"klases nosaukumam jābūt 1-60 simbolus garam",
).SetHttpStatusCode(http.StatusBadRequest)

var ErrDueDateInvalid = srvcerror.New(
	"due_date_invalid",
	"termiņš nav derīgs datums",
).SetHttpStatusCode(http.StatusBadRequest)

var ErrTooManyTasks = srvcerror.New(
	"class_too_many_tasks",
	"klasei var uzdot ne vairāk kā 100 uzdevumus",
).SetHttpStatusCode(http.StatusBadRequest)

var ErrTaskNotFound = srvcerror.New(
	"task_not_found",
	"uzdevums netika atrasts",
).SetHttpStatusCode(http.StatusNotFound)

var ErrNoTasks = srvcerror.New(
	"class_no_tasks",
	"nav izvēlēts neviens uzdevums",
).SetHttpStatusCode(http.StatusBadRequest)

var ErrOwnClass = srvcerror.New(
	"own_class",
	"jūs esat šīs klases skolotājs",
).SetHttpStatusCode(http.StatusConflict)

var ErrUserNotFound = srvcerror.New(
	"user_not_found",
	"lietotājs netika atrasts",
).SetHttpStatusCode(http.StatusNotFound)
