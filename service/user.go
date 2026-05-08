package service

import (
	"fmt"
	"reflect"
	"socialai/backend"
	"socialai/constants"
	"socialai/model"

	"github.com/olivere/elastic/v7"
	"golang.org/x/crypto/bcrypt"
)

// UserExists does a fast ES TermQuery to check whether a username is taken.
// It performs NO password work, so it is safe to call synchronously in the
// HTTP handler before enqueueing the slow bcrypt+write work.
func UserExists(username string) (bool, error) {
	query := elastic.NewTermQuery("username", username)
	result, err := backend.ESBackend.ReadFromES(query, constants.USER_INDEX)
	if err != nil {
		return false, err
	}
	return result.TotalHits() > 0, nil
}

// CheckUser verifies credentials synchronously.
// Called from signinHandler — signin is inherently blocking (client waits for JWT).
// bcrypt.CompareHashAndPassword at cost=10 takes ~100-200 ms; that is acceptable
// for signin because users expect a short wait and concurrency is lower than signup.
func CheckUser(username, password string) (bool, error) {
	query := elastic.NewTermQuery("username", username)
	searchResult, err := backend.ESBackend.ReadFromES(query, constants.USER_INDEX)
	if err != nil {
		return false, err
	}
	if searchResult.TotalHits() == 0 {
		return false, nil
	}

	var userType model.User
	var storedUser model.User
	for _, item := range searchResult.Each(reflect.TypeOf(userType)) {
		storedUser = item.(model.User)
		break
	}

	// bcrypt comparison — will return non-nil error if password doesn't match
	if err := bcrypt.CompareHashAndPassword(
		[]byte(storedUser.Password), []byte(password),
	); err != nil {
		return false, nil
	}

	fmt.Printf("Login as %s\n", username)
	return true, nil
}

// AddUser is kept for direct/synchronous use (e.g. admin tooling, tests).
// The normal HTTP signup path uses the SignupQueue worker instead.
func AddUser(user *model.User) (bool, error) {
	exists, err := UserExists(user.Username)
	if err != nil {
		return false, err
	}
	if exists {
		return false, nil
	}

	hashedBytes, err := bcrypt.GenerateFromPassword([]byte(user.Password), 8)
	if err != nil {
		return false, err
	}
	user.Password = string(hashedBytes)

	if err = backend.ESBackend.SaveToES(user, constants.USER_INDEX, user.Username); err != nil {
		return false, err
	}

	fmt.Printf("User is added: %s\n", user.Username)
	return true, nil
}