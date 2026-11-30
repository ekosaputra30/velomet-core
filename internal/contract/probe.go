package contract

type ProbeData struct {
	HTTPStatus   int
	Server       string
	CDN          string
	Headers      map[string]string
	CookieNames  []string
	HTMLSnippet  string
	AssetURLs    []string
	TTFBms       int
	Redirects    int
	TotalBytes   int
	RequestCount int
	Degraded     bool
	DegradedWhy  string
}

type ProbeSignals struct {
	ServerHeader   string
	PoweredBy      string
	EdgeCacheState string
	GeneratorMeta  string
	AssetPaths     []string
	CookieNames    []string
	DomMarkers     []string
}
