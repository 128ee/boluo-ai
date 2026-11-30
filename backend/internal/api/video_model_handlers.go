package api

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"google-ai-proxy/internal/provider"
)

func GetVideoModels(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"models": provider.GetAllVideoModels()})
}
