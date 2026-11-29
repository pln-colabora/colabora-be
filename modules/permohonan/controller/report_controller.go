package controller

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/pln-colabora/colabora-be/modules/permohonan/dto"
	"github.com/pln-colabora/colabora-be/modules/permohonan/service"
	"github.com/pln-colabora/colabora-be/pkg/utils"
)

type ReportController interface {
	GetDailyReport(*gin.Context)
}

func (c *permohonanController) GetDailyReport(ctx *gin.Context) {
	reports, ok := c.permohonanService.(service.DailyReportService)
	if !ok {
		ctx.JSON(http.StatusInternalServerError, utils.BuildResponseFailed("gagal memuat laporan harian", "report service unavailable", nil))
		return
	}
	result, err := reports.DailyReport(ctx, ctx.MustGet("user_id").(string), ctx.Query("ulp"))
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, dto.ErrReportForbidden) {
			status = http.StatusForbidden
		}
		ctx.JSON(status, utils.BuildResponseFailed("gagal memuat laporan harian", err.Error(), nil))
		return
	}
	ctx.JSON(http.StatusOK, utils.BuildResponseSuccess("berhasil memuat laporan harian", result))
}
