// Code generated from database/migrations/sql/postgres.sql; edit by hand when the schema changes.

package models

import (
	"time"

	"github.com/Ardiputra614/arves-go/database"
)

// Whatsapp adalah baris tabel whatsapps.
type Whatsapp struct {
	database.Model
	Code           string  `db:"code" json:"code"`
	Name           string  `db:"name" json:"name"`
	Number         string  `db:"number" json:"number"`
	QRCode         string  `db:"qr_code" json:"qr_code"`
	Status         string  `db:"status" json:"status"`
	MessagesSent   int     `db:"messages_sent" json:"messages_sent"`
	MessagesFailed int     `db:"messages_failed" json:"messages_failed"`
	LastActivity   *string `db:"last_activity" json:"last_activity"`
	Uptime         string  `db:"uptime" json:"uptime"`
}

// TableName memakai nama tabel lama.
func (Whatsapp) TableName() string { return "whatsapps" }

// Category adalah baris tabel categories.
type Category struct {
	database.Model
	database.SoftDeletes
	Name     string `db:"name" json:"name"`
	IsActive bool   `db:"is_active" json:"is_active"`
}

// TableName memakai nama tabel lama.
func (Category) TableName() string { return "categories" }

// Service adalah baris tabel services.
type Service struct {
	database.Model
	database.SoftDeletes
	Name              string  `db:"name" json:"name"`
	Slug              string  `db:"slug" json:"slug"`
	Logo              *string `db:"logo" json:"logo"`
	LogoPublicID      *string `db:"logo_public_id" json:"logo_public_id"`
	Icon              *string `db:"icon" json:"icon"`
	IconPublicID      *string `db:"icon_public_id" json:"icon_public_id"`
	Banner            *string `db:"banner" json:"banner"`
	BannerPublicID    *string `db:"banner_public_id" json:"banner_public_id"`
	CategoryID        int64   `db:"category_id" json:"category_id"`
	Description       *string `db:"description" json:"description"`
	HowToTopup        *string `db:"how_to_topup" json:"how_to_topup"`
	Notes             *string `db:"notes" json:"notes"`
	CustomerNoFormat  string  `db:"customer_no_format" json:"customer_no_format"`
	ExampleFormat     *string `db:"example_format" json:"example_format"`
	Field1Label       string  `db:"field1_label" json:"field1_label"`
	Field1Placeholder string  `db:"field1_placeholder" json:"field1_placeholder"`
	Field2Label       *string `db:"field2_label" json:"field2_label"`
	Field2Placeholder *string `db:"field2_placeholder" json:"field2_placeholder"`
	IsActive          bool    `db:"is_active" json:"is_active"`
	IsPopular         bool    `db:"is_popular" json:"is_popular"`
	ViewCount         int     `db:"view_count" json:"view_count"`
	// DisplayPriority: prioritas tampil, angka besar lebih dulu, 0 urutan lama.
	DisplayPriority int  `db:"display_priority" json:"display_priority"`
	AidiPayZona     bool `db:"aidipay_zona" json:"aidipay_zona"`
}

// TableName memakai nama tabel lama.
func (Service) TableName() string { return "services" }

// Product adalah baris tabel products.
type Product struct {
	database.Model
	ProductName         string     `db:"product_name" json:"product_name"`
	Slug                string     `db:"slug" json:"slug"`
	Category            string     `db:"category" json:"category"`
	Brand               string     `db:"brand" json:"brand"`
	Type                string     `db:"type" json:"type"`
	ProductType         string     `db:"product_type" json:"product_type"`
	SellerName          string     `db:"seller_name" json:"seller_name"`
	Price               int64      `db:"price" json:"price"`
	SellingPrice        int64      `db:"selling_price" json:"selling_price"`
	Admin               int64      `db:"admin" json:"admin"`
	Commission          int64      `db:"commission" json:"commission"`
	BuyerSKUCode        string     `db:"buyer_sku_code" json:"buyer_sku_code"`
	BuyerProductStatus  bool       `db:"buyer_product_status" json:"buyer_product_status"`
	SellerProductStatus bool       `db:"seller_product_status" json:"seller_product_status"`
	UnlimitedStock      bool       `db:"unlimited_stock" json:"unlimited_stock"`
	Multi               bool       `db:"multi" json:"multi"`
	Stock               string     `db:"stock" json:"stock"`
	MinQuantity         int        `db:"min_quantity" json:"min_quantity"`
	MaxQuantity         int        `db:"max_quantity" json:"max_quantity"`
	StartCutOff         string     `db:"start_cut_off" json:"start_cut_off"`
	EndCutOff           string     `db:"end_cut_off" json:"end_cut_off"`
	CutOffManual        bool       `db:"cut_off_manual" json:"cut_off_manual"`
	Description         *string    `db:"description" json:"description"`
	Provider            string     `db:"provider" json:"provider"`
	LastSyncAt          *time.Time `db:"last_sync_at" json:"last_sync_at"`
	IsActive            bool       `db:"is_active" json:"is_active"`
	Gangguan            bool       `db:"gangguan" json:"gangguan"`
	GangguanReason      *string    `db:"gangguan_reason" json:"gangguan_reason"`
	RetryCount          int        `db:"retry_count" json:"retry_count"`
	MaxRetry            int        `db:"max_retry" json:"max_retry"`
	RetryInterval       int        `db:"retry_interval" json:"retry_interval"`
	NormalizedName      *string    `db:"normalized_name" json:"normalized_name"`
	PriorityProvider    string     `db:"priority_provider" json:"priority_provider"`
	AltProvider         *string    `db:"alt_provider" json:"alt_provider"`
	AltSKUCode          *string    `db:"alt_sku_code" json:"alt_sku_code"`
	AltPrice            *int64     `db:"alt_price" json:"alt_price"`
	AltSellingPrice     *int64     `db:"alt_selling_price" json:"alt_selling_price"`
}

// TableName memakai nama tabel lama.
func (Product) TableName() string { return "products" }

// ProductPasca adalah baris tabel product_pascas.
type ProductPasca struct {
	database.Model
	ProductName         string `db:"product_name" json:"product_name"`
	Slug                string `db:"slug" json:"slug"`
	Category            string `db:"category" json:"category"`
	Brand               string `db:"brand" json:"brand"`
	Type                string `db:"type" json:"type"`
	ProductType         string `db:"product_type" json:"product_type"`
	SellerName          string `db:"seller_name" json:"seller_name"`
	Price               int64  `db:"price" json:"price"`
	SellingPrice        int64  `db:"selling_price" json:"selling_price"`
	BuyerSKUCode        string `db:"buyer_sku_code" json:"buyer_sku_code"`
	BuyerProductStatus  bool   `db:"buyer_product_status" json:"buyer_product_status"`
	SellerProductStatus bool   `db:"seller_product_status" json:"seller_product_status"`
	StartCutOff         string `db:"start_cut_off" json:"start_cut_off"`
	EndCutOff           string `db:"end_cut_off" json:"end_cut_off"`
	Admin               int64  `db:"admin" json:"admin"`
	Commission          int64  `db:"commission" json:"commission"`
	Desc                string `db:"desc" json:"desc"`
}

// TableName memakai nama tabel lama.
func (ProductPasca) TableName() string { return "product_pascas" }

// PaymentMethod adalah baris tabel payment_methods.
type PaymentMethod struct {
	database.Model
	Name          string  `db:"name" json:"name"`
	Code          string  `db:"code" json:"code"`
	Type          string  `db:"type" json:"type"`
	NominalFee    float64 `db:"nominal_fee" json:"nominal_fee"`
	PercentageFee float64 `db:"percentage_fee" json:"percentage_fee"`
	FeeType       string  `db:"fee_type" json:"fee_type"`
	Logo          *string `db:"logo" json:"logo"`
	LogoPublicID  *string `db:"logo_public_id" json:"logo_public_id"`
	SortOrder     int     `db:"sort_order" json:"sort_order"`
	IsActive      bool    `db:"is_active" json:"is_active"`
}

// TableName memakai nama tabel lama.
func (PaymentMethod) TableName() string { return "payment_methods" }

// ProductMargin adalah baris tabel product_margins.
type ProductMargin struct {
	database.Model
	Provider         string  `db:"provider" json:"provider"`
	Category         string  `db:"category" json:"category"`
	MarginType       string  `db:"margin_type" json:"margin_type"`
	NominalMargin    int64   `db:"nominal_margin" json:"nominal_margin"`
	PercentageMargin float64 `db:"percentage_margin" json:"percentage_margin"`
	SortOrder        int     `db:"sort_order" json:"sort_order"`
	IsActive         bool    `db:"is_active" json:"is_active"`
}

// TableName memakai nama tabel lama.
func (ProductMargin) TableName() string { return "product_margins" }

// ProviderCategory adalah baris tabel provider_categories.
type ProviderCategory struct {
	database.Model
	Provider     string     `db:"provider" json:"provider"`
	Category     string     `db:"category" json:"category"`
	ProductCount int        `db:"product_count" json:"product_count"`
	IsActive     bool       `db:"is_active" json:"is_active"`
	LastSyncAt   *time.Time `db:"last_sync_at" json:"last_sync_at"`
}

// TableName memakai nama tabel lama.
func (ProviderCategory) TableName() string { return "provider_categories" }

// CutOffSchedule adalah baris tabel cut_off_schedules.
type CutOffSchedule struct {
	database.Model
	Provider    string  `db:"provider" json:"provider"`
	DayOfWeek   int     `db:"day_of_week" json:"day_of_week"`
	StartTime   *string `db:"start_time" json:"start_time"`
	EndTime     *string `db:"end_time" json:"end_time"`
	Description string  `db:"description" json:"description"`
	IsActive    bool    `db:"is_active" json:"is_active"`
}

// TableName memakai nama tabel lama.
func (CutOffSchedule) TableName() string { return "cut_off_schedules" }

// AuditLog adalah baris tabel audit_logs.
type AuditLog struct {
	ID         int64     `db:"id" json:"id"`
	UserID     *int64    `db:"user_id" json:"user_id"`
	UserRole   *string   `db:"user_role" json:"user_role"`
	Action     string    `db:"action" json:"action"`
	TargetType string    `db:"target_type" json:"target_type"`
	TargetID   string    `db:"target_id" json:"target_id"`
	OldData    *string   `db:"old_data" json:"old_data"`
	NewData    *string   `db:"new_data" json:"new_data"`
	Metadata   *string   `db:"metadata" json:"metadata"`
	IPAddress  *string   `db:"ip_address" json:"ip_address"`
	UserAgent  *string   `db:"user_agent" json:"user_agent"`
	CreatedAt  time.Time `db:"created_at" json:"created_at"`
}

// TableName memakai nama tabel lama.
func (AuditLog) TableName() string { return "audit_logs" }

// Banner adalah baris tabel banners.
type Banner struct {
	database.Model
	database.SoftDeletes
	Title         string  `db:"title" json:"title"`
	Description   *string `db:"description" json:"description"`
	Image         *string `db:"image" json:"image"`
	ImagePublicID *string `db:"image_public_id" json:"image_public_id"`
	Link          *string `db:"link" json:"link"`
	Order         int     `db:"order" json:"order"`
	IsActive      bool    `db:"is_active" json:"is_active"`
}

// TableName memakai nama tabel lama.
func (Banner) TableName() string { return "banners" }

// Faq adalah baris tabel faqs.
type Faq struct {
	database.Model
	Question string `db:"question" json:"question"`
	Answer   string `db:"answer" json:"answer"`
	Order    int    `db:"order" json:"order"`
}

// TableName memakai nama tabel lama.
func (Faq) TableName() string { return "faqs" }

// Voucher adalah baris tabel vouchers.
type Voucher struct {
	database.Model
	database.SoftDeletes
	Code          string    `db:"code" json:"code"`
	DiscountType  string    `db:"discount_type" json:"discount_type"`
	DiscountValue float64   `db:"discount_value" json:"discount_value"`
	MinPurchase   float64   `db:"min_purchase" json:"min_purchase"`
	MaxUses       int       `db:"max_uses" json:"max_uses"`
	UsedCount     int       `db:"used_count" json:"used_count"`
	ValidFrom     time.Time `db:"valid_from" json:"valid_from"`
	ValidUntil    time.Time `db:"valid_until" json:"valid_until"`
	IsActive      bool      `db:"is_active" json:"is_active"`
}

// TableName memakai nama tabel lama.
func (Voucher) TableName() string { return "vouchers" }

// BlogCategory adalah baris tabel blog_categories.
type BlogCategory struct {
	database.Model
	database.SoftDeletes
	Name        string  `db:"name" json:"name"`
	Slug        string  `db:"slug" json:"slug"`
	Type        string  `db:"type" json:"type"`
	Description *string `db:"description" json:"description"`
	Image       *string `db:"image" json:"image"`
	IsActive    bool    `db:"is_active" json:"is_active"`
	Order       int     `db:"order" json:"order"`
}

// TableName memakai nama tabel lama.
func (BlogCategory) TableName() string { return "blog_categories" }

// BlogArticle adalah baris tabel blog_articles.
type BlogArticle struct {
	database.Model
	database.SoftDeletes
	Title         string     `db:"title" json:"title"`
	Slug          string     `db:"slug" json:"slug"`
	Excerpt       *string    `db:"excerpt" json:"excerpt"`
	Content       string     `db:"content" json:"content"`
	CoverImage    *string    `db:"cover_image" json:"cover_image"`
	CoverImagePid *string    `db:"cover_image_pid" json:"cover_image_pid"`
	CategoryID    int64      `db:"category_id" json:"category_id"`
	AuthorName    string     `db:"author_name" json:"author_name"`
	Status        string     `db:"status" json:"status"`
	IsFeatured    bool       `db:"is_featured" json:"is_featured"`
	MetaTitle     *string    `db:"meta_title" json:"meta_title"`
	MetaDesc      *string    `db:"meta_desc" json:"meta_desc"`
	ViewCount     int64      `db:"view_count" json:"view_count"`
	PublishedAt   *time.Time `db:"published_at" json:"published_at"`
	// WriterID adalah akun penulis yang membuatnya lewat token, bila ada.
	WriterID *int64 `db:"writer_id" json:"-"`
}

// TableName memakai nama tabel lama.
func (BlogArticle) TableName() string { return "blog_articles" }

// BlogStory adalah baris tabel blog_stories.
type BlogStory struct {
	database.Model
	database.SoftDeletes
	Title         string     `db:"title" json:"title"`
	Slug          string     `db:"slug" json:"slug"`
	Description   *string    `db:"description" json:"description"`
	CoverImage    *string    `db:"cover_image" json:"cover_image"`
	CoverImagePid *string    `db:"cover_image_pid" json:"cover_image_pid"`
	CategoryID    int64      `db:"category_id" json:"category_id"`
	AuthorName    string     `db:"author_name" json:"author_name"`
	Status        string     `db:"status" json:"status"`
	MetaTitle     *string    `db:"meta_title" json:"meta_title"`
	MetaDesc      *string    `db:"meta_desc" json:"meta_desc"`
	ViewCount     int64      `db:"view_count" json:"view_count"`
	TotalPages    int        `db:"total_pages" json:"total_pages"`
	AvgRating     float64    `db:"avg_rating" json:"avg_rating"`
	RatingCount   int        `db:"rating_count" json:"rating_count"`
	PublishedAt   *time.Time `db:"published_at" json:"published_at"`
}

// TableName memakai nama tabel lama.
func (BlogStory) TableName() string { return "blog_stories" }

// BlogStoryPage adalah baris tabel blog_story_pages.
type BlogStoryPage struct {
	database.Model
	database.SoftDeletes
	StoryID int64   `db:"story_id" json:"story_id"`
	PageNum int     `db:"page_num" json:"page_num"`
	Title   *string `db:"title" json:"title"`
	Content string  `db:"content" json:"content"`
	Image   *string `db:"image" json:"image"`
}

// TableName memakai nama tabel lama.
func (BlogStoryPage) TableName() string { return "blog_story_pages" }

// BlogComment adalah baris tabel blog_comments.
type BlogComment struct {
	database.Model
	database.SoftDeletes
	ArticleID   *int64  `db:"article_id" json:"article_id"`
	StoryID     *int64  `db:"story_id" json:"story_id"`
	StoryPageID *int64  `db:"story_page_id" json:"story_page_id"`
	UserName    string  `db:"user_name" json:"user_name"`
	Email       *string `db:"email" json:"email"`
	Content     string  `db:"content" json:"content"`
	IsApproved  bool    `db:"is_approved" json:"is_approved"`
}

// TableName memakai nama tabel lama.
func (BlogComment) TableName() string { return "blog_comments" }

// BlogRating adalah baris tabel blog_ratings.
type BlogRating struct {
	database.SoftDeletes
	ID        int64     `db:"id" json:"id"`
	ArticleID *int64    `db:"article_id" json:"article_id"`
	StoryID   *int64    `db:"story_id" json:"story_id"`
	IPAddress string    `db:"ip_address" json:"ip_address"`
	Rating    int       `db:"rating" json:"rating"`
	CreatedAt time.Time `db:"created_at" json:"created_at"`
}

// TableName memakai nama tabel lama.
func (BlogRating) TableName() string { return "blog_ratings" }

// BlogView adalah baris tabel blog_views.
type BlogView struct {
	ID        int64     `db:"id" json:"id"`
	ArticleID *int64    `db:"article_id" json:"article_id"`
	StoryID   *int64    `db:"story_id" json:"story_id"`
	IPAddress string    `db:"ip_address" json:"ip_address"`
	UserAgent *string   `db:"user_agent" json:"user_agent"`
	Referer   *string   `db:"referer" json:"referer"`
	CreatedAt time.Time `db:"created_at" json:"created_at"`
}

// TableName memakai nama tabel lama.
func (BlogView) TableName() string { return "blog_views" }

// Provider adalah baris tabel providers.
type Provider struct {
	database.Model
	Name        string  `db:"name" json:"name"`
	DisplayName string  `db:"display_name" json:"display_name"`
	IsActive    bool    `db:"is_active" json:"is_active"`
	ApiURL      string  `db:"api_url" json:"api_url"`
	Config      *string `db:"config" json:"config"`
	Priority    int     `db:"priority" json:"priority"` // 1 = utama, 2 = cadangan
}

// TableName memakai nama tabel lama.
func (Provider) TableName() string { return "providers" }

// ProviderKategori: provider utama dan cadangan satu kategori produk.
type ProviderKategori struct {
	database.Model
	Jenis    string `db:"jenis" json:"jenis"`
	Utama    string `db:"utama" json:"utama"`
	Cadangan string `db:"cadangan" json:"cadangan"`
}

// TableName tanpa akhiran jamak.
func (ProviderKategori) TableName() string { return "provider_kategori" }

// Transaction adalah baris tabel transactions.
type Transaction struct {
	database.Model
	database.SoftDeletes
	UserID            *int64     `db:"user_id" json:"user_id"`
	ProductID         *int64     `db:"product_id" json:"product_id"`
	ProductName       *string    `db:"product_name" json:"product_name"`
	ProductType       *string    `db:"product_type" json:"product_type"`
	CustomerNo        string     `db:"customer_no" json:"customer_no"`
	BuyerSKUCode      string     `db:"buyer_sku_code" json:"buyer_sku_code"`
	OrderID           string     `db:"order_id" json:"order_id"`
	TransactionID     *string    `db:"transaction_id" json:"transaction_id"`
	GrossAmount       float64    `db:"gross_amount" json:"gross_amount"`
	SellingPrice      float64    `db:"selling_price" json:"selling_price"`
	PurchasePrice     float64    `db:"purchase_price" json:"purchase_price"`
	PaymentType       *string    `db:"payment_type" json:"payment_type"`
	PaymentMethodName *string    `db:"payment_method_name" json:"payment_method_name"`
	PaymentMethodCode *string    `db:"payment_method_code" json:"payment_method_code"`
	PaymentStatus     string     `db:"payment_status" json:"payment_status"`
	DigiflazzStatus   string     `db:"digiflazz_status" json:"digiflazz_status"`
	StatusMessage     *string    `db:"status_message" json:"status_message"`
	Quantity          int        `db:"quantity" json:"quantity"`
	PartialCount      *int       `db:"partial_count" json:"partial_count"`
	PartialRemain     *int       `db:"partial_remain" json:"partial_remain"`
	PartialNotifiedAt *time.Time `db:"partial_notified_at" json:"partial_notified_at"`
	RefID             *string    `db:"ref_id" json:"ref_id"`
	SerialNumber      *string    `db:"serial_number" json:"serial_number"`
	CustomerName      *string    `db:"customer_name" json:"customer_name"`
	WaPembeli         string     `db:"wa_pembeli" json:"wa_pembeli"`
	Email             *string    `db:"email" json:"email"`
	// ProviderFallback: provider yang sudah menolak sebelum dialihkan, atau "unsure".
	ProviderFallback      *string    `db:"provider_fallback" json:"provider_fallback"`
	DigiflazzRequest      *string    `db:"digiflazz_request" json:"digiflazz_request"`
	DigiflazzResponse     *string    `db:"digiflazz_response" json:"digiflazz_response"`
	DigiflazzCallback     *string    `db:"digiflazz_callback" json:"digiflazz_callback"`
	DigiflazzFlag         *string    `db:"digiflazz_flag" json:"digiflazz_flag"`
	RetryAt               *time.Time `db:"retry_at" json:"retry_at"`
	RetryCount            int        `db:"retry_count" json:"retry_count"`
	LastErrorCode         *string    `db:"last_error_code" json:"last_error_code"`
	SaldoDebitedAt        *time.Time `db:"saldo_debited_at" json:"saldo_debited_at"`
	SaldoHoldUntil        *time.Time `db:"saldo_hold_until" json:"-"`
	RefundedAt            *time.Time `db:"refunded_at" json:"refunded_at"`
	DigiflazzSentAt       *time.Time `db:"digiflazz_sent_at" json:"digiflazz_sent_at"`
	NextRetryAt           *time.Time `db:"next_retry_at" json:"next_retry_at"`
	IsAdmin               bool       `db:"is_admin" json:"is_admin"`
	CreatedBy             *int64     `db:"created_by" json:"created_by"`
	CreatedByRole         *string    `db:"created_by_role" json:"created_by_role"`
	AdminNote             *string    `db:"admin_note" json:"admin_note"`
	AdminFee              float64    `db:"admin_fee" json:"admin_fee"`
	Fee                   float64    `db:"fee" json:"fee"`
	MerchantFee           float64    `db:"merchant_fee" json:"merchant_fee"`
	ApplicationFee        float64    `db:"application_fee" json:"application_fee"`
	CategoryID            *int64     `db:"category_id" json:"category_id"`
	CategoryName          *string    `db:"category_name" json:"category_name"`
	ProviderName          *string    `db:"provider_name" json:"provider_name"`
	ProviderTrxID         *string    `db:"provider_trx_id" json:"provider_trx_id"`
	Provider              string     `db:"provider" json:"provider"`
	PhoneNumber           *string    `db:"phone_number" json:"phone_number"`
	Profit                *float64   `db:"profit" json:"profit"`
	ProfitMargin          *float64   `db:"profit_margin" json:"profit_margin"`
	MidtransTransactionID *string    `db:"midtrans_transaction_id" json:"midtrans_transaction_id"`
	MidtransOrderID       *string    `db:"midtrans_order_id" json:"midtrans_order_id"`
	MidtransPaymentType   *string    `db:"midtrans_payment_type" json:"midtrans_payment_type"`
	MidtransPaymentURL    *string    `db:"midtrans_payment_url" json:"midtrans_payment_url"`
	MidtransSnapToken     *string    `db:"midtrans_snap_token" json:"midtrans_snap_token"`
	MidtransVa            *string    `db:"midtrans_va" json:"midtrans_va"`
	MidtransQRString      *string    `db:"midtrans_qr_string" json:"midtrans_qr_string"`
	MidtransExpiry        *time.Time `db:"midtrans_expiry" json:"midtrans_expiry"`
	MidtransResponse      *string    `db:"midtrans_response" json:"midtrans_response"`
	IpaymuPaymentURL      *string    `db:"ipaymu_payment_url" json:"ipaymu_payment_url"`
	IpaymuSessionID       *string    `db:"ipaymu_session_id" json:"ipaymu_session_id"`
	IpaymuReference       *string    `db:"ipaymu_reference" json:"ipaymu_reference"`
	IpaymuVa              *string    `db:"ipaymu_va" json:"ipaymu_va"`
	IpaymuQRString        *string    `db:"ipaymu_qr_string" json:"ipaymu_qr_string"`
	IpaymuExpiry          *time.Time `db:"ipaymu_expiry" json:"ipaymu_expiry"`
	IpaymuResponse        *string    `db:"ipaymu_response" json:"ipaymu_response"`
	TripayReference       *string    `db:"tripay_reference" json:"tripay_reference"`
	TripayMethod          *string    `db:"tripay_method" json:"tripay_method"`
	TripayPaymentURL      *string    `db:"tripay_payment_url" json:"tripay_payment_url"`
	TripayPayCode         *string    `db:"tripay_pay_code" json:"tripay_pay_code"`
	TripayQRString        *string    `db:"tripay_qr_string" json:"tripay_qr_string"`
	TripayExpiry          *time.Time `db:"tripay_expiry" json:"tripay_expiry"`
	TripayResponse        *string    `db:"tripay_response" json:"tripay_response"`
	AidiPayReference      *string    `db:"aidipay_reference" json:"aidipay_reference"`
	AidiPayPaymentURL     *string    `db:"aidipay_payment_url" json:"aidipay_payment_url"`
	AidiPayPayCode        *string    `db:"aidipay_pay_code" json:"aidipay_pay_code"`
	AidiPayQRString       *string    `db:"aidipay_qr_string" json:"aidipay_qr_string"`
	AidiPayExpiry         *time.Time `db:"aidipay_expiry" json:"aidipay_expiry"`
	AidiPayResponse       *string    `db:"aidipay_response" json:"aidipay_response"`
	VoucherCode           *string    `db:"voucher_code" json:"voucher_code"`
	VoucherDiscount       float64    `db:"voucher_discount" json:"voucher_discount"`
	VoucherHeld           *bool      `db:"voucher_held" json:"-"`
	ReminderCount         int        `db:"reminder_count" json:"reminder_count"`
	Signature             *string    `db:"signature" json:"signature"`
	CallbackVerified      bool       `db:"callback_verified" json:"callback_verified"`
	PaidAt                *time.Time `db:"paid_at" json:"paid_at"`
}

// TableName memakai nama tabel lama.
func (Transaction) TableName() string { return "transactions" }

// ServiceReview adalah ulasan pembeli untuk satu layanan. Name sudah
// disamarkan saat disimpan.
type ServiceReview struct {
	database.Model
	ServiceID     int64  `db:"service_id" json:"service_id"`
	TransactionID int64  `db:"transaction_id" json:"transaction_id"`
	Name          string `db:"name" json:"name"`
	Rating        int    `db:"rating" json:"rating"`
	Comment       string `db:"comment" json:"comment"`
	IsHidden      bool   `db:"is_hidden" json:"is_hidden"`
}

// TableName memakai tabel baru ARVES GO.
func (ServiceReview) TableName() string { return "service_reviews" }

// ServiceMerge mencatat layanan yang digabung ke layanan lain.
type ServiceMerge struct {
	database.Model
	SourceID int64  `db:"source_id" json:"source_id"`
	TargetID int64  `db:"target_id" json:"target_id"`
	OldName  string `db:"old_name" json:"old_name"` // nama tujuan sebelum digabung
	NewName  string `db:"new_name" json:"new_name"`
	Moved    string `db:"moved" json:"moved"` // JSON produk yang dipindah
}

// TableName memakai tabel baru ARVES GO.
func (ServiceMerge) TableName() string { return "service_merges" }
