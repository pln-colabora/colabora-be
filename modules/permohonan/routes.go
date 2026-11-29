package permohonan

import (
	"github.com/gin-gonic/gin"
	"github.com/pln-colabora/colabora-be/middlewares"
	"github.com/pln-colabora/colabora-be/modules/auth/service"
	"github.com/pln-colabora/colabora-be/modules/permohonan/controller"
	"github.com/pln-colabora/colabora-be/pkg/constants"
	"github.com/samber/do"
	"gorm.io/gorm"
)

func RegisterRoutes(server *gin.Engine, injector *do.Injector) {
	permohonanController := do.MustInvoke[controller.PermohonanController](injector)
	changes := permohonanController.(controller.WorkflowChangesController)
	reports := permohonanController.(controller.ReportController)
	jwtService := do.MustInvokeNamed[service.JWTService](injector, constants.JWTService)

	permohonanRoutes := server.Group("/api/permohonan")
	permohonanRoutes.Use(middlewares.Authenticate(jwtService))
	permohonanRoutes.Use(middlewares.RequirePermohonanAccess(do.MustInvokeNamed[*gorm.DB](injector, constants.DB)))
	{
		permohonanRoutes.POST("", permohonanController.Create)
		permohonanRoutes.POST("/import-eis", permohonanController.ImportEIS)
		permohonanRoutes.PUT("/:id/draft", permohonanController.EditEISDraft)
		permohonanRoutes.DELETE("/:id/draft", permohonanController.DeleteEISDraft)
		permohonanRoutes.POST("/:id/draft/continue", permohonanController.ContinueEISDraft)
		permohonanRoutes.POST("/:id/survei", permohonanController.SubmitSurvey)
		permohonanRoutes.POST("/:id/verifikasi-prioritas", changes.SubmitPriority)
		permohonanRoutes.PUT("/:id/survei", changes.EditSurvey)
		permohonanRoutes.PUT("/:id/wo-vendor/konstruksi/documents", changes.ReviseConstructionDocuments)
		permohonanRoutes.GET("/:id/activities/:workflow_node/revisions", changes.GetRevisions)
		permohonanRoutes.POST("/:id/rab-kko-kkf", permohonanController.SubmitRAB)
		permohonanRoutes.POST("/:id/permohonan-perluasan", permohonanController.SubmitExpansion)
		permohonanRoutes.POST("/:id/wo-vendor/tiang", permohonanController.SubmitWOTiang)
		permohonanRoutes.POST("/:id/wo-vendor/:wo_type/export", permohonanController.ExportVendorWO)
		permohonanRoutes.POST("/:id/wo-vendor/konstruksi", permohonanController.SubmitWOConstruction)
		permohonanRoutes.POST("/:id/reservasi-material", permohonanController.SubmitReservation)
		permohonanRoutes.POST("/:id/tera-app", permohonanController.SubmitTera)
		permohonanRoutes.POST("/:id/wo-pdkb", permohonanController.SubmitWOPDKB)
		permohonanRoutes.POST("/:id/pelaksanaan-konstruksi", permohonanController.SubmitConstructionExecution)
		permohonanRoutes.POST("/:id/pdkb-dokumentasi", permohonanController.SubmitPDKBDocumentation)
		permohonanRoutes.POST("/:id/energize-jaringan", permohonanController.SubmitEnergize)
		permohonanRoutes.POST("/:id/pemasangan-sr-app", permohonanController.SubmitSRAPP)
		permohonanRoutes.POST("/:id/closing", permohonanController.SubmitClosing)
		permohonanRoutes.POST("/:id/vendor-assignments", permohonanController.AssignVendor)
		permohonanRoutes.GET("", permohonanController.GetAll)
		permohonanRoutes.GET("/laporan-harian", reports.GetDailyReport)
		permohonanRoutes.GET("/:id/activities/:workflow_node", permohonanController.GetActivity)
		permohonanRoutes.GET("/:id/activities/:workflow_node/export", permohonanController.ExportActivity)
		permohonanRoutes.GET("/:id/activities", permohonanController.GetActivities)
		permohonanRoutes.GET("/:id/logs", permohonanController.GetLogs)
		permohonanRoutes.GET("/:id", permohonanController.GetById)
		permohonanRoutes.DELETE("/:id", changes.DeletePermohonan)
	}

	tariffRoutes := server.Group("/api/tariffs")
	tariffRoutes.Use(middlewares.Authenticate(jwtService))
	tariffRoutes.GET("", permohonanController.GetTariffOptions)

	scheduleRoutes := server.Group("/api/pdkb/schedules")
	scheduleRoutes.Use(middlewares.Authenticate(jwtService))
	scheduleRoutes.GET("", changes.ListPDKBSchedules)
	scheduleRoutes.POST("", changes.SavePDKBSchedule)
	scheduleRoutes.PUT("/:schedule_id", changes.SavePDKBSchedule)
	scheduleRoutes.DELETE("/:schedule_id", changes.DeletePDKBSchedule)
}
