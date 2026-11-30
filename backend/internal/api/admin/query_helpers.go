package admin

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// applyDateRange adds an inclusive start date and an exclusive next-day end date.
// Admin lists use the same YYYY-MM-DD semantics across all modules.
func applyDateRange(c *gin.Context, query *gorm.DB, column string) (*gorm.DB, bool) {
	start := strings.TrimSpace(c.Query("start_date"))
	end := strings.TrimSpace(c.Query("end_date"))
	if start != "" {
		value, err := time.Parse("2006-01-02", start)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "开始日期格式无效，应为 YYYY-MM-DD"})
			return query, false
		}
		query = query.Where(column+" >= ?", value)
	}
	if end != "" {
		value, err := time.Parse("2006-01-02", end)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "结束日期格式无效，应为 YYYY-MM-DD"})
			return query, false
		}
		query = query.Where(column+" < ?", value.AddDate(0, 0, 1))
	}
	if start != "" && end != "" && start > end {
		c.JSON(http.StatusBadRequest, gin.H{"error": "开始日期不能晚于结束日期"})
		return query, false
	}
	return query, true
}
