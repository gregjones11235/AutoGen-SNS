package backend

import (
	"bytes"
	"fmt"
	"socialai/constants"
	"socialai/model"

	"golang.org/x/crypto/bcrypt"
)

// ─────────────────────────────────────────────
// Upload Queue
// ─────────────────────────────────────────────

// UploadTask holds everything a worker needs to complete one upload.
// The file bytes are read into memory by the handler so the multipart.File
// can be closed immediately after enqueuing, before GCS/ES work begins.
type UploadTask struct {
	Post *model.Post
	Data []byte // raw file bytes
}

const (
	UploadQueueCapacity = 500 // buffered channel size; tune to peak burst
	UploadWorkerCount   = 10  // concurrent workers; caps simultaneous GCS writes

	SignupQueueCapacity = 1000 // signup bursts harder than upload
	SignupWorkerCount   = 20   // bcrypt is CPU-bound; more workers = more parallelism
	BcryptCost          = 8   // standard cost; safe to raise to 12 for production
)

// UploadQueue is the in-process message queue between the HTTP handler
// (producer) and the worker pool (consumers).
var UploadQueue chan UploadTask

// InitUploadQueue creates the buffered channel and starts the worker pool.
// Must be called after InitGCSBackend and InitElasticsearchBackend.
func InitUploadQueue() {
	UploadQueue = make(chan UploadTask, UploadQueueCapacity)
	for i := 0; i < UploadWorkerCount; i++ {
		go uploadWorker()
	}
	fmt.Printf("Upload queue started: capacity=%d workers=%d\n", UploadQueueCapacity, UploadWorkerCount)
}

func uploadWorker() {
	for task := range UploadQueue {
		processUploadTask(task)
	}
}

func processUploadTask(task UploadTask) {
	reader := bytes.NewReader(task.Data)

	medialink, err := GCSBackend.SaveToGCS(reader, task.Post.Id)
	if err != nil {
		fmt.Printf("[upload-worker] GCS upload failed for post %s: %v\n", task.Post.Id, err)
		return
	}
	task.Post.Url = medialink

	if err := ESBackend.SaveToES(task.Post, constants.POST_INDEX, task.Post.Id); err != nil {
		fmt.Printf("[upload-worker] ES save failed for post %s: %v\n", task.Post.Id, err)
		return
	}

	fmt.Printf("[upload-worker] post %s saved successfully\n", task.Post.Id)
}

// ─────────────────────────────────────────────
// Signup Queue
// ─────────────────────────────────────────────

// SignupTask holds the plain-text password and the User struct.
// bcrypt hashing happens inside the worker, off the HTTP goroutine.
type SignupTask struct {
	User          *model.User
	PlainPassword string
}

// SignupQueue is the async channel for signup requests.
var SignupQueue chan SignupTask

// InitSignupQueue creates the buffered channel and starts the worker pool.
// Must be called after InitElasticsearchBackend.
func InitSignupQueue() {
	SignupQueue = make(chan SignupTask, SignupQueueCapacity)
	for i := 0; i < SignupWorkerCount; i++ {
		go signupWorker()
	}
	fmt.Printf("Signup queue started: capacity=%d workers=%d\n", SignupQueueCapacity, SignupWorkerCount)
}

func signupWorker() {
	for task := range SignupQueue {
		processSignupTask(task)
	}
}

// processSignupTask: bcrypt hash + ES write, runs entirely in a worker goroutine.
func processSignupTask(task SignupTask) {
	// 1. bcrypt — the slow CPU step, now off the HTTP path
	hashedBytes, err := bcrypt.GenerateFromPassword([]byte(task.PlainPassword), BcryptCost)
	if err != nil {
		fmt.Printf("[signup-worker] bcrypt failed for user %s: %v\n", task.User.Username, err)
		return
	}
	task.User.Password = string(hashedBytes)

	// 2. write to ES
	if err := ESBackend.SaveToES(task.User, constants.USER_INDEX, task.User.Username); err != nil {
		fmt.Printf("[signup-worker] ES save failed for user %s: %v\n", task.User.Username, err)
		return
	}

	fmt.Printf("[signup-worker] user %s saved successfully\n", task.User.Username)
}