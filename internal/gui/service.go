package gui

import (
	"lnfdler/internal/catalog"
	"lnfdler/internal/lnfun"
	"lnfdler/internal/reader"
)

// Service 聚合客户端与服务。
type Service struct {
	HTTP     *lnfun.Client
	Catalog  *catalog.Searcher
	Fetcher  *reader.Fetcher
	Exporter *reader.Exporter
	Cache    *reader.Cache
	Filters  *catalog.Filters
}

// NewService 创建。
func NewService() *Service {
	c := lnfun.New()
	return &Service{
		HTTP:     c,
		Catalog:  catalog.New(c),
		Fetcher:  reader.NewFetcher(c),
		Exporter: reader.NewExporter(c),
		Cache:    reader.NewCache(),
		Filters:  catalog.NewFilters(),
	}
}
