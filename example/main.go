package main

import (
	"log"
	"net/http"

	pdfengine "github.com/SORNISITH/pdf-engine"
)

// main [Private]: starts the example server.
func main() {
	engine := pdfengine.New(pdfengine.Config{})
	if err := engine.Init(); err != nil {
		log.Fatal(err)
	}
	log.Println("open http://127.0.0.1:7274/pdf/view/<name>")
	log.Fatal(http.ListenAndServe("127.0.0.1:7274", engine.Handler("/pdf")))
}
