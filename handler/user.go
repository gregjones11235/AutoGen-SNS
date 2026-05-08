package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"socialai/backend"
	"socialai/model"
	"socialai/service"
	"time"

	jwt "github.com/form3tech-oss/jwt-go"
)

// usernameRegex is compiled once at startup.
// The rule rejects a single lowercase letter or digit (^[a-z0-9]$),
// so any username of length >= 2 passes.
var usernameRegex = regexp.MustCompile(`^[a-z0-9]$`)

func signupHandler(w http.ResponseWriter, r *http.Request) {
	fmt.Println("Received one signup request")
	w.Header().Set("Content-Type", "text/plain")

	// Decode JSON body → model.User
	var user model.User
	if err := json.NewDecoder(r.Body).Decode(&user); err != nil {
		http.Error(w, "Cannot decode user data from client", http.StatusBadRequest)
		fmt.Printf("Cannot decode user data from client: %v\n", err)
		return
	}

	// Validate: username and password must be non-empty;
	// username must not be a single alphanumeric character.
	if user.Username == "" || user.Password == "" || usernameRegex.MatchString(user.Username) {
		http.Error(w, "Invalid username or password", http.StatusBadRequest)
		fmt.Println("Invalid username or password")
		return
	}

	// Synchronous duplicate check — fast ES TermQuery, no bcrypt involved.
	exists, err := service.UserExists(user.Username)
	if err != nil {
		http.Error(w, "Failed to check user in Elasticsearch", http.StatusInternalServerError)
		fmt.Printf("Failed to check user in Elasticsearch: %v\n", err)
		return
	}
	if exists {
		http.Error(w, "User already exists", http.StatusBadRequest)
		fmt.Printf("User already exists: %s\n", user.Username)
		return
	}

	// Enqueue the slow work (bcrypt + ES write) to the signup worker pool.
	task := backend.SignupTask{
		User:          &user,
		PlainPassword: user.Password, // pass plain text; worker does the hashing
	}

	select {
	case backend.SignupQueue <- task:
		// 202 Accepted: request received, processing asynchronously.
		w.WriteHeader(http.StatusAccepted)
		fmt.Printf("Signup task enqueued for user: %s\n", user.Username)
	default:
		http.Error(w, "Server is busy, please retry later", http.StatusServiceUnavailable)
		fmt.Println("Signup queue is full, request rejected")
	}
}

var mySigningKey = []byte("secret")

func signinHandler(w http.ResponseWriter, r *http.Request) {
	fmt.Println("Received one signin request")
	w.Header().Set("Content-Type", "text/plain")

	var user model.User
	if err := json.NewDecoder(r.Body).Decode(&user); err != nil {
		http.Error(w, "Cannot decode user data from client", http.StatusBadRequest)
		fmt.Printf("Cannot decode user data from client: %v\n", err)
		return
	}

	success, err := service.CheckUser(user.Username, user.Password)
	if err != nil {
		http.Error(w, "Failed to read user from Elasticsearch", http.StatusInternalServerError)
		fmt.Printf("Failed to read user from Elasticsearch: %v\n", err)
		return
	}
	if !success {
		http.Error(w, "User doesn't exist or wrong password", http.StatusUnauthorized)
		fmt.Println("User doesn't exist or wrong password")
		return
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"username": user.Username,
		"exp":      time.Now().Add(time.Hour * 24).Unix(),
	})
	tokenString, err := token.SignedString(mySigningKey)
	if err != nil {
		http.Error(w, "Failed to generate token", http.StatusInternalServerError)
		fmt.Printf("Failed to generate token: %v\n", err)
		return
	}

	w.Write([]byte(tokenString))
}