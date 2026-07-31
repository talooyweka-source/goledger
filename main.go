package main

import (
	"encoding/json" 
	"fmt"           
	"net/http"      
)

type Account struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	Type string `json:"type"`
}

func main() {
	chartOfAccounts := []Account{
		{ID: 1000, Name: "Cash", Type: "Asset"},
		{ID: 2000, Name: "Accounts Payable", Type: "Liability"},
		{ID: 4000, Name: "Sales Revenue", Type: "Revenue"},
	}

	http.HandleFunc("/api/accounts", func(w http.ResponseWriter, r *http.Request) {
		
		w.Header().Set("Content-Type", "application/json")
		
		json.NewEncoder(w).Encode(chartOfAccounts)
	})

	http.Handle("/", http.FileServer(http.Dir("static")))

	fmt.Println("GoLedger Backend is running on http://localhost:8080")
	http.ListenAndServe(":8080", nil)
}