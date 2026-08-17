package main

import (
	"log"
	"net/http"

	"germplasm-service/internal/clock"
	"germplasm-service/internal/httpapi"
	"germplasm-service/internal/service"
	"germplasm-service/internal/store"
)

func main() {
	st := store.NewMemoryStore()
	svc := service.NewService(st, clock.RealClock{})
	handler := httpapi.NewHandler(svc)

	log.Println("林木种质冷藏轮换服务启动，监听 :8080")
	if err := http.ListenAndServe(":8080", handler); err != nil {
		log.Fatal(err)
	}
}
