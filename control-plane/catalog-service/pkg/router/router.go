/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package router

import (
	"github.com/dsx-ai-factory/run-ai/control-plane/catalog-service/internal/generated/pkg/api"
	"github.com/dsx-ai-factory/run-ai/control-plane/catalog-service/pkg/clients"
	assetsClient "github.com/dsx-ai-factory/run-ai/control-plane/catalog-service/pkg/clients/assets"
	"github.com/dsx-ai-factory/run-ai/control-plane/catalog-service/pkg/config"
	"github.com/dsx-ai-factory/run-ai/control-plane/catalog-service/pkg/services"
	middlewares "github.com/dsx-ai-factory/run-ai/runai-application-packages/old-auth-token-middleware"
	runconfig "github.com/dsx-ai-factory/run-ai/runai-common-packages/config"
	logginghttp "github.com/dsx-ai-factory/run-ai/runai-common-packages/logging/http"
	runaimetrics "github.com/dsx-ai-factory/run-ai/runai-common-packages/metrics/http"
	runaictx "github.com/dsx-ai-factory/run-ai/runai-common-packages/runaictx/http"
	tracing "github.com/dsx-ai-factory/run-ai/runai-common-packages/tracing/http"
	"github.com/go-chi/chi/v5"
	"net/http"
)

func CreateRouter() chi.Router {
	healthApiService := services.NewHealthApiService()
	healthApiController := api.NewHealthAPIController(healthApiService)

	ngcClient := clients.NewNGCClient()
	assetsClientInstance := assetsClient.Get()
	imagesApiService := services.NewImagesAPIService(ngcClient, assetsClientInstance)
	imagesApiController := api.NewImagesAPIController(imagesApiService)

	registriesApiService := services.NewRegistriesAPIService()
	registriesApiController := api.NewRegistriesAPIController(registriesApiService)

	inferencesApiService := services.NewInferencesAPIService()
	inferencesApiController := api.NewInferencesAPIController(inferencesApiService)

	rightSizingApiController := api.NewRightSizingAPIController(services.NewRightSizingAPIService())

	helmReposApiService := services.NewHelmReposAPIService(assetsClientInstance)
	helmReposApiController := api.NewHelmReposAPIController(helmReposApiService)

	settingsApiService := services.NewSettingsService()
	settingsApiController := api.NewSettingsAPIController(settingsApiService)

	router := api.NewRouter()

	common := []func(http.Handler) http.Handler{
		tracing.HttpMiddleware, runaictx.ContextMiddleware, runaimetrics.HttpMiddleware, logginghttp.HttpMiddleware, middlewares.PreserveJwtToken,
	}
	memorySettings := runconfig.Get[*config.ModelMemory]()
	memoryController := api.NewModelMemoryAPIController(services.NewModelMemoryAPIService(memorySettings))
	api.AddRoutes(router.With(memoryWriteDeadline(memorySettings.Timeout())).With(common...).With(memoryRequestBody), memoryController)

	router.Group(func(router chi.Router) {
		router.Use(common...)

		api.AddRoutes(router, healthApiController)
		api.AddRoutes(router, imagesApiController)
		api.AddRoutes(router, inferencesApiController)
		api.AddRoutes(router, rightSizingApiController)
		api.AddRoutes(router, registriesApiController)
		api.AddRoutes(router, helmReposApiController)
		api.AddRoutes(router, settingsApiController)
	})

	return router
}
