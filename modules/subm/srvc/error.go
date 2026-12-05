package srvc

import (
	"fmt"
	"net/http"

	"github.com/programme-lv/backend/common/srvcerror"
)

var ErrSubmTooLong = srvcerror.New(
	"subm_too_long",
	fmt.Sprintf("Maksimālais koda garums ir %d KB.", MaxSubmLengthKB),
).SetHttpStatusCode(http.StatusBadRequest)

var ErrDuplicateSubmission = srvcerror.New(
	"duplicate_submission",
	"Jūs jau esat iesūtījis šo risinājumu.",
).SetHttpStatusCode(http.StatusConflict)

var ErrUserNotFound = srvcerror.New(
	"user_not_found",
	"Norādītais lietotājs netika atrasts.",
).SetHttpStatusCode(http.StatusNotFound)

var ErrInvalidProgLang = srvcerror.New(
	"invalid_programming_language",
	"Norādīta programmēšanas valoda nav iespējota.",
).SetHttpStatusCode(http.StatusBadRequest)

var ErrSubmissionNotFound = srvcerror.New(
	"submission_not_found",
	"Atbilstošais iesūtījums netika atrasts",
).SetHttpStatusCode(http.StatusNotFound)

var ErrSolutionNotFound = srvcerror.New(
	"solution_not_found",
	"Risinājums netika atrasts",
).SetHttpStatusCode(http.StatusNotFound)

var ErrProfileNotFound = srvcerror.New(
	"solution_profile_not_found",
	"Risinājuma profils netika atrasts",
).SetHttpStatusCode(http.StatusNotFound)

var ErrInvalidProfileFilter = srvcerror.New(
	"invalid_profile_filter",
	"Nederīgs profilu atlases filtrs",
).SetHttpStatusCode(http.StatusBadRequest)

var ErrInternal = srvcerror.ErrInternal
