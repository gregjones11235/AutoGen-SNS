// 在 router.go 的 InitRouter() 里添加这一行：
// router.Handle("/health", http.HandlerFunc(healthHandler)).Methods("GET")
//
// 同时新建 handler/health.go：

package handler

import (
	"encoding/json"
	"net/http"
	"time"
)

func healthHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"status": "ok",
		"time":   time.Now().Unix(),
	})
}
