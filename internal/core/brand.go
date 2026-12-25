package core

// BrandText is what a brand shows users, in one language. An empty field falls
// back to the brand's value for its default language.
type BrandText struct {
	Name              string `json:"name,omitempty"`
	ActivationMessage string `json:"activation_message,omitempty"`
	TermsURL          string `json:"terms_url,omitempty"`
	PrivacyURL        string `json:"privacy_url,omitempty"`
	SupportURL        string `json:"support_url,omitempty"`
}

// Region is one deployment of the platform that a brand's app can use.
type Region struct {
	Code       string `json:"code"`
	Name       string `json:"name"`
	APIBaseURL string `json:"api_base_url"`
}
