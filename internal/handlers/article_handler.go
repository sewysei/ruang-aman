package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"ruangaman/internal/cloudinary"
	"ruangaman/internal/database"
	"ruangaman/internal/middleware"
	"ruangaman/internal/models"
	"ruangaman/internal/security"
)

const maxArticleThumbnailSize = 5 << 20

type ArticleHandler struct {
	store      *database.Store
	cloudinary *cloudinary.Service
}

func NewArticleHandler(store *database.Store, cld *cloudinary.Service) *ArticleHandler {
	return &ArticleHandler{store: store, cloudinary: cld}
}

func writeArticleError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success": false,
		"message": message,
	})
}

func (h *ArticleHandler) GetArticles(w http.ResponseWriter, r *http.Request) {
	category := strings.TrimSpace(r.URL.Query().Get("category"))
	articles, err := h.store.GetArticles(category)
	if err != nil {
		writeArticleError(w, http.StatusInternalServerError, "Belum dapat mengambil materi edukasi saat ini. Silakan coba kembali.")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "data": articles})
}

func (h *ArticleHandler) GetArticle(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	article, err := h.store.GetArticle(id)
	if err != nil {
		writeArticleError(w, http.StatusNotFound, "Materi edukasi yang kamu cari tidak ditemukan.")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "data": article})
}

func validateArticle(article *models.Article) string {
	article.Category = strings.TrimSpace(article.Category)
	article.Title = strings.TrimSpace(article.Title)
	article.ShortDescription = strings.TrimSpace(article.ShortDescription)
	article.Content = strings.TrimSpace(article.Content)
	if article.Category == "" {
		return "Kategori materi masih perlu dilengkapi."
	}
	if article.Title == "" {
		return "Judul materi masih perlu dilengkapi."
	}
	if article.ShortDescription == "" {
		return "Deskripsi singkat masih perlu dilengkapi."
	}
	if article.Content == "" {
		return "Isi materi masih perlu dilengkapi."
	}
	if article.ReadTimeMinutes < 1 {
		return "Waktu baca harus minimal 1 menit."
	}
	return ""
}

func (h *ArticleHandler) decodeArticleRequest(r *http.Request, existing *models.Article) (*models.Article, error) {
	if !strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "multipart/form-data") {
		var article models.Article
		if err := json.NewDecoder(r.Body).Decode(&article); err != nil {
			return nil, err
		}
		if existing != nil && article.Thumbnail == "" {
			article.Thumbnail = existing.Thumbnail
		}
		return &article, nil
	}

	if err := r.ParseMultipartForm(maxArticleThumbnailSize + 1<<20); err != nil {
		return nil, err
	}
	article := models.Article{}
	if existing != nil {
		article = *existing
	}
	article.Category = r.FormValue("category")
	article.Title = r.FormValue("title")
	article.ShortDescription = r.FormValue("short_description")
	article.Content = r.FormValue("content")
	if value := strings.TrimSpace(r.FormValue("read_time_minutes")); value != "" {
		readTime, err := strconv.Atoi(value)
		if err != nil {
			return nil, fmt.Errorf("waktu baca belum berupa angka yang valid")
		}
		article.ReadTimeMinutes = readTime
	}

	file, header, err := r.FormFile("thumbnail")
	if err == nil {
		defer file.Close()
		data, readErr := io.ReadAll(io.LimitReader(file, maxArticleThumbnailSize+1))
		if readErr != nil || len(data) == 0 {
			return nil, fmt.Errorf("thumbnail kosong atau belum dapat dibaca")
		}
		if len(data) > maxArticleThumbnailSize {
			return nil, fmt.Errorf("ukuran thumbnail melebihi 5 MB")
		}
		mimeType, validationErr := security.ValidateEvidenceFile(data, header.Filename)
		if validationErr != nil || !strings.HasPrefix(mimeType, "image/") {
			return nil, fmt.Errorf("thumbnail harus berupa gambar JPG, PNG, atau WEBP")
		}
		if h.cloudinary == nil || !h.cloudinary.IsConfigured() {
			return nil, fmt.Errorf("layanan Cloudinary belum dikonfigurasi")
		}
		uploaded, uploadErr := h.cloudinary.UploadFile(data, header.Filename)
		if uploadErr != nil {
			return nil, uploadErr
		}
		article.Thumbnail = uploaded.SecureURL
	} else if !errors.Is(err, http.ErrMissingFile) {
		return nil, err
	}
	return &article, nil
}

func (h *ArticleHandler) CreateArticle(w http.ResponseWriter, r *http.Request) {
	article, err := h.decodeArticleRequest(r, nil)
	if err != nil {
		writeArticleError(w, http.StatusBadRequest, "Data artikel atau thumbnail belum dapat diproses. Silakan periksa kembali.")
		return
	}
	if message := validateArticle(article); message != "" {
		writeArticleError(w, http.StatusBadRequest, message)
		return
	}
	if err := h.store.CreateArticle(article); err != nil {
		writeArticleError(w, http.StatusInternalServerError, "Artikel belum dapat disimpan. Silakan coba kembali.")
		return
	}
	claims := middleware.GetClaims(r)
	if claims != nil {
		h.store.AppendAuditLog(claims.UserID, claims.DisplayName, claims.Role, "CREATE_ARTICLE", "", "Menambahkan artikel: "+article.Title)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "message": "Artikel berhasil ditambahkan.", "data": article})
}

func (h *ArticleHandler) UpdateArticle(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	existing, err := h.store.GetArticle(id)
	if err != nil {
		writeArticleError(w, http.StatusNotFound, "Artikel yang akan diperbarui tidak ditemukan.")
		return
	}
	article, err := h.decodeArticleRequest(r, existing)
	if err != nil {
		writeArticleError(w, http.StatusBadRequest, "Perubahan artikel atau thumbnail belum dapat diproses. Silakan periksa kembali.")
		return
	}
	article.ID = id
	if message := validateArticle(article); message != "" {
		writeArticleError(w, http.StatusBadRequest, message)
		return
	}
	if err := h.store.UpdateArticle(article); err != nil {
		writeArticleError(w, http.StatusNotFound, "Artikel yang akan diperbarui tidak ditemukan.")
		return
	}
	claims := middleware.GetClaims(r)
	if claims != nil {
		h.store.AppendAuditLog(claims.UserID, claims.DisplayName, claims.Role, "UPDATE_ARTICLE", "", "Memperbarui artikel: "+article.Title)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "message": "Artikel berhasil diperbarui.", "data": article})
}

func (h *ArticleHandler) DeleteArticle(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	article, _ := h.store.GetArticle(id)
	if err := h.store.DeleteArticle(id); err != nil {
		writeArticleError(w, http.StatusNotFound, "Artikel yang akan dihapus tidak ditemukan.")
		return
	}
	title := id
	if article != nil {
		title = article.Title
	}
	claims := middleware.GetClaims(r)
	if claims != nil {
		h.store.AppendAuditLog(claims.UserID, claims.DisplayName, claims.Role, "DELETE_ARTICLE", "", "Menghapus artikel: "+title)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "message": "Artikel berhasil dihapus."})
}
