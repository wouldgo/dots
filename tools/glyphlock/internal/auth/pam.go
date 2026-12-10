package auth

/*
#cgo LDFLAGS: -lpam
#include <security/pam_appl.h>
#include <stdlib.h>
#include <string.h>

static int conv(int n, const struct pam_message **msg,
		struct pam_response **resp, void *data) {
	struct pam_response *r = calloc(n, sizeof(struct pam_response));
	if (r == NULL)
		return PAM_BUF_ERR;
	for (int i = 0; i < n; i++) {
		int style = msg[i]->msg_style;
		if (style == PAM_PROMPT_ECHO_OFF || style == PAM_PROMPT_ECHO_ON) {
			r[i].resp = strdup((const char *)data);
			if (r[i].resp == NULL) {
				for (int j = 0; j < i; j++)
					free(r[j].resp);
				free(r);
				return PAM_BUF_ERR;
			}
		}
	}
	*resp = r;
	return PAM_SUCCESS;
}

static int check(const char *service, const char *user, const char *password) {
	struct pam_conv c = { conv, (void *)password };
	pam_handle_t *h = NULL;
	int r = pam_start(service, user, &c, &h);
	if (r != PAM_SUCCESS)
		return r;
	r = pam_authenticate(h, 0);
	// A failed credential refresh (Kerberos and the like) must not keep the
	// user locked out: its result is deliberately ignored, as in swaylock.
	if (r == PAM_SUCCESS)
		pam_setcred(h, PAM_REFRESH_CRED);
	pam_end(h, r);
	return r;
}
*/
import "C"

import (
	"fmt"
	"unsafe"
)

// Check blocks for seconds after a wrong password (PAM's delay). A wrong
// password is false without an error; an error is PAM unable to tell.
// password is copied into C memory that is zeroed before being freed.
func Check(service, user string, password []byte) (bool, error) {
	cService := C.CString(service)
	defer C.free(unsafe.Pointer(cService))
	cUser := C.CString(user)
	defer C.free(unsafe.Pointer(cUser))

	n := len(password)
	cPass := (*C.char)(C.calloc(C.size_t(n+1), 1))
	pass := unsafe.Slice((*byte)(unsafe.Pointer(cPass)), n+1)
	copy(pass, password)
	defer C.free(unsafe.Pointer(cPass))
	defer clear(pass)

	switch r := C.check(cService, cUser, cPass); r {
	case C.PAM_SUCCESS:
		return true, nil
	case C.PAM_AUTH_ERR, C.PAM_MAXTRIES:
		return false, nil
	default:
		return false, fmt.Errorf("pam service %q: %s", service, C.GoString(C.pam_strerror(nil, r)))
	}
}
