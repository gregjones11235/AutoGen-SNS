package handler

import (
	"net/http"

	jwtMiddleware "github.com/auth0/go-jwt-middleware"
	jwt "github.com/form3tech-oss/jwt-go"
	"github.com/gorilla/handlers"
	"github.com/gorilla/mux"
)

func InitRouter() http.Handler {

	jwtMiddleware := jwtMiddleware.New(jwtMiddleware.Options{
		ValidationKeyGetter: func(token *jwt.Token) (interface{}, error) {
			return []byte(mySigningKey), nil
		},
		SigningMethod: jwt.SigningMethodHS256,
	})

	router := mux.NewRouter()

	router.Handle("/upload", jwtMiddleware.Handler(http.HandlerFunc(uploadHandler))).Methods("POST")
	router.Handle("/search", jwtMiddleware.Handler(http.HandlerFunc(searchHandler))).Methods("GET")
	router.Handle("/post/{id}", jwtMiddleware.Handler(http.HandlerFunc(deleteHandler))).Methods("DELETE")
	router.Handle("/health", http.HandlerFunc(healthHandler)).Methods("GET")

	router.Handle("/signin", http.HandlerFunc(signinHandler)).Methods("POST")
	router.Handle("/signup", http.HandlerFunc(signupHandler)).Methods("POST")

	originsOk := handlers.AllowedOrigins([]string{"*"})
	headersOk := handlers.AllowedHeaders([]string{"Authorization", "Content-Type"})
	methodsOk := handlers.AllowedMethods([]string{"GET", "POST", "DELETE"})

	return handlers.CORS(originsOk, headersOk, methodsOk)(router)
}

// FE http://store.laioffer.com:8080/dir/page.html

// BE
// http://store.laioffer.com/dir1/abc/page.html  Same
// https://store.laioffer.com/dir/page.html.     Different: differ protocol
// http://store.laioffer.com:8081/dir/page.html. Differt: differ port
// http://news.laioffer.com:8080/dir/page.html.  Different
