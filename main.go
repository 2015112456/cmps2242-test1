// Roger Zheng
// CMPS 2242 Final Project - Image Processing and Hosting API
// This Go server provides endpoints for user management, image upload (file and URL), image editing, and metadata storage.
// It uses PostgreSQL to store original and edited images as byte arrays, along with user info and image metadata.
// The server will support basic image processing operations like grayscale conversion and resizing (for now).
package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"log"
	"net/http"
	"strconv"

	_ "github.com/lib/pq"
	"golang.org/x/image/draw"
)

type application struct {
	db *sql.DB
}

func main() {
	connStr := "postgres://rzheng:07505732176x@localhost:5432/imageeditordb?sslmode=disable"

	db, err := sql.Open("postgres", connStr)
	if err != nil {
		log.Fatal(err)
	}

	app := &application{db: db}

	http.HandleFunc("/users", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			app.createUserHandler(w, r)
			return
		}
		if r.Method == http.MethodGet {
			app.getUserHandler(w, r)
			return
		}
		http.Error(w, "method not allowed", 405)
	})
	http.HandleFunc("/upload", app.uploadHandler)
	http.HandleFunc("/upload/url", app.uploadFromURLHandler)
	http.HandleFunc("/edit", app.editHandler)
	http.HandleFunc("/image", app.getImageHandler)
	http.HandleFunc("/images/data", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			app.saveImageDataHandler(w, r)
			return
		}
		if r.Method == http.MethodGet {
			app.getImageDataHandler(w, r)
			return
		}
		http.Error(w, "method not allowed", 405)
	})

	log.Println("Server running on :4000")
	log.Fatal(http.ListenAndServe(":4000", nil))
}

// -------- Models --------

type User struct {
	UserID   int64  `json:"user_id"`
	Username string `json:"username"`
	Password string `json:"password"`
	Email    string `json:"email"`
}

type UploadURLRequest struct {
	URL string `json:"url"`
}

type EditRequest struct {
	OriginalImageID int64  `json:"original_image_id"`
	Operation       string `json:"operation"`
}

// -------- Handlers --------

// Create new user (for testing, no auth implemented)
func (app *application) createUserHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "invalid method", 405)
		return
	}

	var user User
	if err := json.NewDecoder(r.Body).Decode(&user); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}

	err := app.insertUser(&user)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}

	json.NewEncoder(w).Encode(user)
}

// Get user by id (for testing, no auth implemented)
func (app *application) getUserHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "invalid method", 405)
		return
	}

	idStr := r.URL.Query().Get("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		http.Error(w, "invalid id", 400)
		return
	}

	user, err := app.getUser(id)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}

	json.NewEncoder(w).Encode(user)
}

// Upload image file, read bytes, and save to DB
func (app *application) uploadHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "invalid method", http.StatusMethodNotAllowed)
		return
	}

	// upload image
	file, _, err := r.FormFile("image")
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	defer file.Close()

	// read bytes
	buf := new(bytes.Buffer)
	buf.ReadFrom(file)

	// insert into DB
	var id int64
	err = app.db.QueryRow(`
		INSERT INTO originalimages (user_id, original_image)
		VALUES ($1, $2)
		RETURNING original_image_id
	`, 1, buf.Bytes()).Scan(&id)

	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}

	json.NewEncoder(w).Encode(map[string]int64{"original_image_id": id})
}

// Upload image from URL, fetch bytes, validate, and save to DB
func (app *application) uploadFromURLHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "invalid method", 405)
		return
	}

	var req UploadURLRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}

	if req.URL == "" {
		http.Error(w, "url required", 400)
		return
	}

	// fetch image
	resp, err := http.Get(req.URL)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		http.Error(w, "failed to fetch image", 400)
		return
	}

	// read bytes
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}

	// validate image
	_, _, err = image.Decode(bytes.NewReader(data))
	if err != nil {
		http.Error(w, "invalid image format", 400)
		return
	}

	// insert into DB
	var id int64
	err = app.db.QueryRow(`
		INSERT INTO originalimages (user_id, original_image)
		VALUES ($1, $2)
		RETURNING original_image_id
	`, 1, data).Scan(&id)

	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}

	json.NewEncoder(w).Encode(map[string]int64{
		"original_image_id": id,
	})
}

// Get original or edited image bytes by id and type
func (app *application) getImageHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "invalid method", 405)
		return
	}

	imgType := r.URL.Query().Get("type")
	idStr := r.URL.Query().Get("id")

	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		http.Error(w, "invalid id", 400)
		return
	}

	var data []byte

	switch imgType {
	case "original":
		data, err = app.getOriginalImage(id)
	case "edited":
		data, err = app.getEditedImage(id)
	default:
		http.Error(w, "invalid type", 400)
		return
	}

	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}

	_, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		http.Error(w, "invalid image", 500)
		return
	}

	switch format {
	case "png":
		w.Header().Set("Content-Type", "image/png")
	default:
		w.Header().Set("Content-Type", "image/jpeg")
	}

	w.Write(data)
}

// Save image metadata (notes, etc) for an original image
func (app *application) saveImageDataHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "invalid method", 405)
		return
	}

	idStr := r.URL.Query().Get("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		http.Error(w, "invalid id", 400)
		return
	}

	var payload map[string]interface{}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}

	if err := app.saveImageData(id, payload); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}

	json.NewEncoder(w).Encode(map[string]string{"status": "saved"})
}

// Get image metadata (notes, etc) for an original image
func (app *application) getImageDataHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "invalid method", 405)
		return
	}

	idStr := r.URL.Query().Get("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		http.Error(w, "invalid id", 400)
		return
	}

	data, err := app.getImageData(id)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.Write(data)
}

// Edit image based on operation and save result as new edited image
func (app *application) editHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "invalid method", 405)
		return
	}

	var req EditRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}

	imgBytes, err := app.getOriginalImage(req.OriginalImageID)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}

	img, format, err := image.Decode(bytes.NewReader(imgBytes))
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}

	processed := processImage(img, req.Operation)

	outBuf := new(bytes.Buffer)
	switch format {
	case "png":
		png.Encode(outBuf, processed)
	default:
		jpeg.Encode(outBuf, processed, nil)
	}

	var editID int64
	err = app.db.QueryRow(`
		INSERT INTO editedimages (original_image_id, edited_image)
		VALUES ($1, $2)
		RETURNING edit_image_id
	`, req.OriginalImageID, outBuf.Bytes()).Scan(&editID)

	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}

	json.NewEncoder(w).Encode(map[string]string{
		"edit_image_id": strconv.FormatInt(editID, 10),
	})
}

// -------- DB --------

func (app *application) insertUser(user *User) error {
	return app.db.QueryRow(`
		INSERT INTO users (username, password, email)
		VALUES ($1, $2, $3)
		RETURNING user_id
	`, user.Username, user.Password, user.Email).Scan(&user.UserID)
}

func (app *application) getUser(id int64) (*User, error) {
	var user User
	err := app.db.QueryRow(`
		SELECT user_id, username, password, email
		FROM users
		WHERE user_id=$1
	`, id).Scan(&user.UserID, &user.Username, &user.Password, &user.Email)

	if err != nil {
		return nil, err
	}

	return &user, nil
}

func (app *application) getOriginalImage(id int64) ([]byte, error) {
	var data []byte
	err := app.db.QueryRow(`
		SELECT original_image FROM originalimages WHERE original_image_id=$1
	`, id).Scan(&data)
	return data, err
}

func (app *application) getEditedImage(id int64) ([]byte, error) {
	var data []byte
	err := app.db.QueryRow(`
		SELECT edited_image FROM editedimages WHERE edit_image_id=$1
	`, id).Scan(&data)
	return data, err
}

func (app *application) saveImageData(id int64, payload map[string]interface{}) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	_, err = app.db.Exec(`
		UPDATE originalimages
		SET notes = $1
		WHERE original_image_id = $2
	`, data, id)

	return err
}

func (app *application) getImageData(id int64) ([]byte, error) {
	var data []byte

	err := app.db.QueryRow(`
		SELECT notes FROM originalimages
		WHERE original_image_id = $1
	`, id).Scan(&data)

	return data, err
}

// -------- Image Processing --------

func processImage(img image.Image, op string) image.Image {
	switch op {
	case "grayscale":
		return toGrayscale(img)
	case "resize":
		return resize(img, 200, 200)
	default:
		return img
	}
}

func toGrayscale(src image.Image) image.Image {
	bounds := src.Bounds()
	gray := image.NewGray(bounds)

	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			c := color.GrayModel.Convert(src.At(x, y))
			gray.Set(x, y, c)
		}
	}
	return gray
}

func resize(src image.Image, w, h int) image.Image {
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Over, nil)
	return dst
}
