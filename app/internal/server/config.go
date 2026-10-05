package server

// Config contains only HTTP runtime settings. Process configuration and
// concrete dependency construction belong to cmd/server.
type Config struct {
	Env                     string
	Port                    string
	AppBaseURL              string
	TrustRenderProxyHeaders bool
}

func (config Config) IsProd() bool          { return config.Env == "prod" }
func (config Config) ServerAddress() string { return ":" + config.Port }
