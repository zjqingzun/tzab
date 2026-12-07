package main

import (
	"log"
	"net/http"
	"os"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
)

var resourceRegistry *ResourceRegistry

func main() {
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file found; using environment variables")
	}

	configureAdmin()

	registry, err := newResourceRegistry(os.Getenv("RESOURCE_REGISTRY_FILE"))
	if err != nil {
		log.Fatal("Failed to initialize Resource Registry: ", err)
	}
	resourceRegistry = registry

	router := gin.Default()

	router.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"status":  "healthy",
			"service": "protected-resource",
		})
	})

	// Admin Dashboard and Resource Registry management.
	registerAdminRoutes(router)

	// Existing protected document APIs.
	router.GET("/documents", getDocuments)
	router.GET("/documents/:id", getDocumentByID)

	port := os.Getenv("RESOURCE_PORT")
	if port == "" {
		port = "8081"
	}
	log.Printf("Resource service running on port %s", port)
	if err := router.Run(":" + port); err != nil {
		log.Fatal("Failed to start Resource Service: ", err)
	}
}
