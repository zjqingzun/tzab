package main

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// GET /documents
// Lấy danh sách tất cả tài liệu.
func getDocuments(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"message": "Documents retrieved successfully",
		"data":    documents,
	})
}

// GET /documents/:id
// Lấy thông tin tài liệu theo ID.
func getDocumentByID(c *gin.Context) {
	id := c.Param("id")

	for _, document := range documents {
		if document.ID == id {
			c.JSON(http.StatusOK, gin.H{
				"message": "Document retrieved successfully",
				"data":    document,
			})
			return
		}
	}

	c.JSON(http.StatusNotFound, gin.H{
		"message": "Document not found",
	})
}
