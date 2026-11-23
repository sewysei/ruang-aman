package handlers

import (
	"encoding/json"
	"net/http"
	"strings"

	"ruangaman/internal/database"
	"ruangaman/internal/middleware"
	"ruangaman/internal/models"
)

type ArticleHandler struct {
	store *database.Store
}

func NewArticleHandler(store *database.Store) *ArticleHandler {
	return &ArticleHandler{store: store}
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

func (h *ArticleHandler) CreateArticle(w http.ResponseWriter, r *http.Request) {
	var article models.Article
	if err := json.NewDecoder(r.Body).Decode(&article); err != nil {
		writeArticleError(w, http.StatusBadRequest, "Data artikel belum dapat dibaca. Silakan periksa kembali.")
		return
	}
	if message := validateArticle(&article); message != "" {
		writeArticleError(w, http.StatusBadRequest, message)
		return
	}
	if err := h.store.CreateArticle(&article); err != nil {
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
	var article models.Article
	if err := json.NewDecoder(r.Body).Decode(&article); err != nil {
		writeArticleError(w, http.StatusBadRequest, "Perubahan artikel belum dapat dibaca. Silakan periksa kembali.")
		return
	}
	if message := validateArticle(&article); message != "" {
		writeArticleError(w, http.StatusBadRequest, message)
		return
	}
	article.ID = id
	if err := h.store.UpdateArticle(&article); err != nil {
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
