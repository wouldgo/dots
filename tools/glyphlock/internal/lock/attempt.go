package lock

import (
	"log"
	"time"

	"glyphlock/internal/auth"
)

const (
	maxPassword = 1024 // bytes
	wrongShown  = 2 * time.Second
)

// attempt is the password from its first key to PAM's answer. While
// verifying, exactly one answer is due on result.
type attempt struct {
	password   *auth.Password
	verifying  bool
	result     chan bool
	wrongUntil time.Time
	wrongOver  <-chan time.Time // nil unless a wrong password is shown
}

func newAttempt() attempt {
	return attempt{
		password:   auth.NewPassword(maxPassword),
		verifying:  false,
		result:     make(chan bool, 1),
		wrongUntil: time.Time{},
		wrongOver:  nil,
	}
}

func (a *attempt) submit(service, user string) {
	a.verifying = true
	go verify(service, user, a.password.Take(), a.result)
}

func (a *attempt) reject() {
	a.verifying = false
	a.wrongUntil = time.Now().Add(wrongShown)
	a.wrongOver = time.After(wrongShown)
}

func (a *attempt) wrong() bool { return time.Now().Before(a.wrongUntil) }

// verify zeroes password when done; it runs off the main loop because PAM
// sleeps after a wrong password. A failure of PAM itself counts as a wrong
// password, so the user can try again.
func verify(service, user string, password []byte, result chan<- bool) {
	ok, err := auth.Check(service, user, password)
	clear(password)
	if err != nil {
		log.Printf("checking the password: %v", err)
	}
	result <- ok
}
