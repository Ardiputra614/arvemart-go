-- Skema dasar ARVEMART (PostgreSQL), disalin dari arvemart-nextjs lib/schema-pg.ts.
-- Setiap perintah dipisah baris "-- ;;". Semua memakai IF NOT EXISTS, jadi aman di database lama.
CREATE OR REPLACE FUNCTION set_updated_at()
  RETURNS trigger AS $$
  BEGIN
  NEW.updated_at = now();
  RETURN NEW;
  END;
  $$ LANGUAGE plpgsql
-- ;;
CREATE TABLE IF NOT EXISTS users (
  id BIGSERIAL PRIMARY KEY,
  name VARCHAR(255) NOT NULL,
  email VARCHAR(255) NOT NULL,
  no_hp VARCHAR(255) NOT NULL,
  password VARCHAR(255) NOT NULL,
  role VARCHAR(50) NOT NULL DEFAULT 'user',
  is_active BOOLEAN NOT NULL DEFAULT TRUE,
  email_verified BOOLEAN NOT NULL DEFAULT FALSE,
  created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  deleted_at TIMESTAMP NULL,
  CONSTRAINT uq_users_email UNIQUE (email)
)
-- ;;
CREATE TABLE IF NOT EXISTS whatsapps (
  id BIGSERIAL PRIMARY KEY,
  code VARCHAR(255) NOT NULL,
  name VARCHAR(255) NOT NULL,
  number VARCHAR(255) NOT NULL,
  qr_code TEXT NOT NULL,
  status VARCHAR(255) NOT NULL,
  messages_sent INTEGER NOT NULL DEFAULT 0,
  messages_failed INTEGER NOT NULL DEFAULT 0,
  last_activity VARCHAR(255) NULL,
  uptime VARCHAR(255) NOT NULL,
  created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
)
-- ;;
CREATE TABLE IF NOT EXISTS categories (
  id BIGSERIAL PRIMARY KEY,
  name VARCHAR(255) NOT NULL,
  is_active BOOLEAN NOT NULL DEFAULT TRUE,
  created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  deleted_at TIMESTAMP NULL
)
-- ;;
CREATE INDEX IF NOT EXISTS idx_categories_is_active ON categories (is_active)
-- ;;
CREATE TABLE IF NOT EXISTS services (
  id BIGSERIAL PRIMARY KEY,
  name VARCHAR(255) NOT NULL,
  slug VARCHAR(255) NOT NULL,
  logo VARCHAR(255) NULL,
  logo_public_id VARCHAR(255) NULL,
  icon VARCHAR(255) NULL,
  icon_public_id VARCHAR(255) NULL,
  category_id BIGINT NOT NULL,
  description TEXT NULL,
  how_to_topup TEXT NULL,
  notes TEXT NULL,
  customer_no_format VARCHAR(20) NOT NULL DEFAULT 'satu_input' CHECK (customer_no_format IN ('satu_input','dua_input')),
  example_format TEXT NULL,
  field1_label VARCHAR(255) NOT NULL DEFAULT 'User ID',
  field1_placeholder VARCHAR(255) NOT NULL DEFAULT 'Masukkan User ID',
  field2_label VARCHAR(255) NULL,
  field2_placeholder VARCHAR(255) NULL,
  is_active BOOLEAN NOT NULL DEFAULT TRUE,
  is_popular BOOLEAN NOT NULL DEFAULT FALSE,
  view_count INTEGER NOT NULL DEFAULT 0,
  created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  deleted_at TIMESTAMP NULL,
  CONSTRAINT uq_services_slug UNIQUE (slug)
)
-- ;;
CREATE INDEX IF NOT EXISTS idx_services_category ON services (category_id)
-- ;;
CREATE INDEX IF NOT EXISTS idx_services_is_active ON services (is_active)
-- ;;
CREATE INDEX IF NOT EXISTS idx_services_is_popular ON services (is_popular)
-- ;;
CREATE TABLE IF NOT EXISTS products (
  id BIGSERIAL PRIMARY KEY,
  product_name VARCHAR(255) NOT NULL,
  slug VARCHAR(255) NOT NULL,
  category VARCHAR(255) NOT NULL,
  brand VARCHAR(255) NOT NULL,
  type VARCHAR(255) NOT NULL,
  product_type VARCHAR(50) NOT NULL,
  seller_name VARCHAR(255) NOT NULL,
  price BIGINT NOT NULL,
  selling_price BIGINT NOT NULL,
  admin BIGINT NOT NULL,
  commission BIGINT NOT NULL,
  buyer_sku_code VARCHAR(255) NOT NULL,
  buyer_product_status BOOLEAN NOT NULL DEFAULT TRUE,
  seller_product_status BOOLEAN NOT NULL DEFAULT TRUE,
  unlimited_stock BOOLEAN NOT NULL DEFAULT FALSE,
  multi BOOLEAN NOT NULL DEFAULT FALSE,
  stock VARCHAR(50) NOT NULL DEFAULT '0',
  min_quantity INTEGER NOT NULL DEFAULT 1,
  max_quantity INTEGER NOT NULL DEFAULT 1,
  start_cut_off VARCHAR(5) NOT NULL DEFAULT '00:00',
  end_cut_off VARCHAR(5) NOT NULL DEFAULT '23:59',
  description TEXT NULL,
  provider VARCHAR(50) NOT NULL DEFAULT 'digiflazz',
  last_sync_at TIMESTAMP NULL,
  is_active BOOLEAN NOT NULL DEFAULT TRUE,
  gangguan BOOLEAN NOT NULL DEFAULT FALSE,
  gangguan_reason TEXT NULL,
  retry_count INTEGER NOT NULL DEFAULT 0,
  max_retry INTEGER NOT NULL DEFAULT 3,
  retry_interval INTEGER NOT NULL DEFAULT 5,
  normalized_name VARCHAR(255) NULL,
  priority_provider VARCHAR(50) NOT NULL DEFAULT '',
  alt_provider VARCHAR(50) NULL,
  alt_sku_code VARCHAR(255) NULL,
  alt_price BIGINT NULL,
  alt_selling_price BIGINT NULL,
  created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  CONSTRAINT uq_products_buyer_sku_code UNIQUE (buyer_sku_code)
)
-- ;;
CREATE INDEX IF NOT EXISTS idx_products_category ON products (category)
-- ;;
CREATE INDEX IF NOT EXISTS idx_products_product_type ON products (product_type)
-- ;;
CREATE INDEX IF NOT EXISTS idx_products_gangguan ON products (gangguan)
-- ;;
CREATE INDEX IF NOT EXISTS idx_products_normalized_name ON products (normalized_name)
-- ;;
CREATE TABLE IF NOT EXISTS product_pascas (
  id BIGSERIAL PRIMARY KEY,
  product_name VARCHAR(255) NOT NULL,
  slug VARCHAR(255) NOT NULL,
  category VARCHAR(255) NOT NULL,
  brand VARCHAR(255) NOT NULL,
  product_type VARCHAR(50) NOT NULL,
  seller_name VARCHAR(255) NOT NULL,
  price BIGINT NOT NULL,
  selling_price BIGINT NOT NULL,
  buyer_sku_code VARCHAR(255) NOT NULL,
  buyer_product_status BOOLEAN NOT NULL DEFAULT FALSE,
  seller_product_status BOOLEAN NOT NULL DEFAULT FALSE,
  start_cut_off VARCHAR(255) NOT NULL,
  end_cut_off VARCHAR(255) NOT NULL,
  admin BIGINT NOT NULL,
  commission BIGINT NOT NULL,
  "desc" VARCHAR(255) NOT NULL,
  created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
)
-- ;;
CREATE INDEX IF NOT EXISTS idx_product_pascas_slug ON product_pascas (slug)
-- ;;
CREATE INDEX IF NOT EXISTS idx_product_pascas_category ON product_pascas (category)
-- ;;
CREATE INDEX IF NOT EXISTS idx_product_pascas_product_type ON product_pascas (product_type)
-- ;;
CREATE TABLE IF NOT EXISTS payment_methods (
  id BIGSERIAL PRIMARY KEY,
  name VARCHAR(255) NOT NULL,
  code VARCHAR(20) NOT NULL,
  type VARCHAR(20) NOT NULL,
  nominal_fee NUMERIC(18,2) NOT NULL DEFAULT 0,
  percentage_fee DOUBLE PRECISION NOT NULL DEFAULT 0,
  fee_type VARCHAR(20) NOT NULL DEFAULT 'flat',
  logo VARCHAR(255) NULL,
  logo_public_id VARCHAR(255) NULL,
  sort_order INTEGER NOT NULL DEFAULT 0,
  is_active BOOLEAN NOT NULL DEFAULT TRUE,
  created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  CONSTRAINT uq_payment_methods_code UNIQUE (code)
)
-- ;;
CREATE INDEX IF NOT EXISTS idx_payment_methods_type ON payment_methods (type)
-- ;;
CREATE INDEX IF NOT EXISTS idx_payment_methods_is_active ON payment_methods (is_active)
-- ;;
CREATE TABLE IF NOT EXISTS product_margins (
  id BIGSERIAL PRIMARY KEY,
  provider VARCHAR(50) NOT NULL DEFAULT 'vipreseller',
  category VARCHAR(255) NOT NULL,
  margin_type VARCHAR(20) NOT NULL DEFAULT 'flat',
  nominal_margin BIGINT NOT NULL DEFAULT 0,
  percentage_margin DOUBLE PRECISION NOT NULL DEFAULT 0,
  sort_order INTEGER NOT NULL DEFAULT 0,
  is_active BOOLEAN NOT NULL DEFAULT TRUE,
  created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  CONSTRAINT uq_product_margins_provider_category UNIQUE (provider, category)
)
-- ;;
CREATE INDEX IF NOT EXISTS idx_product_margins_is_active ON product_margins (is_active)
-- ;;
CREATE TABLE IF NOT EXISTS provider_categories (
  id BIGSERIAL PRIMARY KEY,
  provider VARCHAR(50) NOT NULL DEFAULT 'vipreseller',
  category VARCHAR(255) NOT NULL,
  product_count INTEGER NOT NULL DEFAULT 0,
  is_active BOOLEAN NOT NULL DEFAULT TRUE,
  last_sync_at TIMESTAMP NULL,
  created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  CONSTRAINT uq_provider_categories_provider_category UNIQUE (provider, category)
)
-- ;;
CREATE INDEX IF NOT EXISTS idx_provider_categories_is_active ON provider_categories (is_active)
-- ;;
CREATE TABLE IF NOT EXISTS profil_aplikasis (
  id BIGSERIAL PRIMARY KEY,
  application_name VARCHAR(255) NOT NULL,
  application_fee VARCHAR(255) NOT NULL,
  saldo DOUBLE PRECISION NOT NULL DEFAULT 0,
  saldo_vip DOUBLE PRECISION NOT NULL DEFAULT 0,
  terms_condition TEXT NOT NULL,
  privacy_policy TEXT NOT NULL,
  refund_policy TEXT NOT NULL,
  logo VARCHAR(255) NOT NULL,
  no_wa VARCHAR(255) NOT NULL,
  instagram VARCHAR(255) NOT NULL,
  facebook VARCHAR(255) NOT NULL,
  twitter VARCHAR(255) NOT NULL,
  business_email VARCHAR(255) NOT NULL,
  business_phone VARCHAR(255) NOT NULL,
  business_address VARCHAR(255) NOT NULL,
  created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
)
-- ;;
CREATE TABLE IF NOT EXISTS cut_off_schedules (
  id BIGSERIAL PRIMARY KEY,
  provider VARCHAR(50) NOT NULL,
  day_of_week INTEGER NOT NULL DEFAULT -1,
  start_time VARCHAR(5) NULL,
  end_time VARCHAR(5) NULL,
  description VARCHAR(255) NOT NULL DEFAULT '',
  is_active BOOLEAN NOT NULL DEFAULT TRUE,
  created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
)
-- ;;
CREATE INDEX IF NOT EXISTS idx_cut_off_schedules_provider ON cut_off_schedules (provider)
-- ;;
CREATE TABLE IF NOT EXISTS email_verifieds (
  id BIGSERIAL PRIMARY KEY,
  user_id BIGINT NOT NULL,
  token VARCHAR(255) NOT NULL,
  expired_at TIMESTAMP NOT NULL,
  created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
)
-- ;;
CREATE TABLE IF NOT EXISTS password_resets (
  id BIGSERIAL PRIMARY KEY,
  user_id BIGINT NOT NULL,
  token VARCHAR(255) NOT NULL,
  expired_at TIMESTAMP NOT NULL,
  created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
)
-- ;;
CREATE TABLE IF NOT EXISTS audit_logs (
  id BIGSERIAL PRIMARY KEY,
  user_id BIGINT NULL,
  user_role VARCHAR(50) NULL,
  action VARCHAR(100) NOT NULL,
  target_type VARCHAR(100) NOT NULL,
  target_id VARCHAR(255) NOT NULL,
  old_data JSONB NULL,
  new_data JSONB NULL,
  metadata JSONB NULL,
  ip_address VARCHAR(100) NULL,
  user_agent VARCHAR(500) NULL,
  created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
)
-- ;;
CREATE INDEX IF NOT EXISTS idx_audit_logs_user_id ON audit_logs (user_id)
-- ;;
CREATE INDEX IF NOT EXISTS idx_audit_logs_action ON audit_logs (action)
-- ;;
CREATE INDEX IF NOT EXISTS idx_audit_logs_target ON audit_logs (target_type, target_id)
-- ;;
CREATE INDEX IF NOT EXISTS idx_audit_logs_created_at ON audit_logs (created_at)
-- ;;
CREATE TABLE IF NOT EXISTS banners (
  id BIGSERIAL PRIMARY KEY,
  title VARCHAR(255) NOT NULL,
  description TEXT NULL,
  image VARCHAR(255) NULL,
  image_public_id VARCHAR(255) NULL,
  link VARCHAR(255) NULL,
  "order" INTEGER NOT NULL DEFAULT 0,
  is_active BOOLEAN NOT NULL DEFAULT TRUE,
  created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  deleted_at TIMESTAMP NULL
)
-- ;;
CREATE INDEX IF NOT EXISTS idx_banners_is_active ON banners (is_active)
-- ;;
CREATE TABLE IF NOT EXISTS faqs (
  id BIGSERIAL PRIMARY KEY,
  question TEXT NOT NULL,
  answer TEXT NOT NULL,
  "order" INTEGER NOT NULL DEFAULT 0,
  created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
)
-- ;;
CREATE TABLE IF NOT EXISTS vouchers (
  id BIGSERIAL PRIMARY KEY,
  code VARCHAR(50) NOT NULL,
  discount_type VARCHAR(20) NOT NULL,
  discount_value DOUBLE PRECISION NOT NULL,
  min_purchase DOUBLE PRECISION NOT NULL DEFAULT 0,
  max_uses INTEGER NOT NULL DEFAULT 0,
  used_count INTEGER NOT NULL DEFAULT 0,
  valid_from TIMESTAMP NOT NULL,
  valid_until TIMESTAMP NOT NULL,
  is_active BOOLEAN NOT NULL DEFAULT TRUE,
  created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  deleted_at TIMESTAMP NULL,
  CONSTRAINT uq_vouchers_code UNIQUE (code)
)
-- ;;
CREATE INDEX IF NOT EXISTS idx_vouchers_is_active ON vouchers (is_active)
-- ;;
CREATE TABLE IF NOT EXISTS blog_categories (
  id BIGSERIAL PRIMARY KEY,
  name VARCHAR(255) NOT NULL,
  slug VARCHAR(255) NOT NULL,
  type VARCHAR(20) NOT NULL DEFAULT 'both',
  description TEXT NULL,
  image VARCHAR(500) NULL,
  is_active BOOLEAN NOT NULL DEFAULT TRUE,
  "order" INTEGER NOT NULL DEFAULT 0,
  created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  deleted_at TIMESTAMP NULL,
  CONSTRAINT uq_blog_categories_slug UNIQUE (slug)
)
-- ;;
CREATE INDEX IF NOT EXISTS idx_blog_categories_type ON blog_categories (type)
-- ;;
CREATE INDEX IF NOT EXISTS idx_blog_categories_is_active ON blog_categories (is_active)
-- ;;
CREATE TABLE IF NOT EXISTS blog_articles (
  id BIGSERIAL PRIMARY KEY,
  title VARCHAR(500) NOT NULL,
  slug VARCHAR(500) NOT NULL,
  excerpt TEXT NULL,
  content TEXT NOT NULL,
  cover_image VARCHAR(500) NULL,
  cover_image_pid VARCHAR(255) NULL,
  category_id BIGINT NOT NULL,
  author_name VARCHAR(255) NOT NULL DEFAULT 'Admin',
  status VARCHAR(20) NOT NULL DEFAULT 'draft',
  is_featured BOOLEAN NOT NULL DEFAULT FALSE,
  meta_title VARCHAR(500) NULL,
  meta_desc TEXT NULL,
  view_count BIGINT NOT NULL DEFAULT 0,
  published_at TIMESTAMP NULL,
  created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  deleted_at TIMESTAMP NULL,
  CONSTRAINT uq_blog_articles_slug UNIQUE (slug)
)
-- ;;
CREATE INDEX IF NOT EXISTS idx_blog_articles_category ON blog_articles (category_id)
-- ;;
CREATE INDEX IF NOT EXISTS idx_blog_articles_status ON blog_articles (status)
-- ;;
CREATE INDEX IF NOT EXISTS idx_blog_articles_published_at ON blog_articles (published_at)
-- ;;
CREATE TABLE IF NOT EXISTS blog_stories (
  id BIGSERIAL PRIMARY KEY,
  title VARCHAR(500) NOT NULL,
  slug VARCHAR(500) NOT NULL,
  description TEXT NULL,
  cover_image VARCHAR(500) NULL,
  cover_image_pid VARCHAR(255) NULL,
  category_id BIGINT NOT NULL,
  author_name VARCHAR(255) NOT NULL DEFAULT 'Admin',
  status VARCHAR(20) NOT NULL DEFAULT 'draft',
  meta_title VARCHAR(500) NULL,
  meta_desc TEXT NULL,
  view_count BIGINT NOT NULL DEFAULT 0,
  total_pages INTEGER NOT NULL DEFAULT 0,
  avg_rating DOUBLE PRECISION NOT NULL DEFAULT 0,
  rating_count INTEGER NOT NULL DEFAULT 0,
  published_at TIMESTAMP NULL,
  created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  deleted_at TIMESTAMP NULL,
  CONSTRAINT uq_blog_stories_slug UNIQUE (slug)
)
-- ;;
CREATE INDEX IF NOT EXISTS idx_blog_stories_category ON blog_stories (category_id)
-- ;;
CREATE INDEX IF NOT EXISTS idx_blog_stories_status ON blog_stories (status)
-- ;;
CREATE INDEX IF NOT EXISTS idx_blog_stories_published_at ON blog_stories (published_at)
-- ;;
CREATE TABLE IF NOT EXISTS blog_story_pages (
  id BIGSERIAL PRIMARY KEY,
  story_id BIGINT NOT NULL,
  page_num INTEGER NOT NULL,
  title VARCHAR(500) NULL,
  content TEXT NOT NULL,
  image VARCHAR(500) NULL,
  created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  deleted_at TIMESTAMP NULL
)
-- ;;
CREATE INDEX IF NOT EXISTS idx_blog_story_pages_story ON blog_story_pages (story_id)
-- ;;
CREATE TABLE IF NOT EXISTS blog_comments (
  id BIGSERIAL PRIMARY KEY,
  article_id BIGINT NULL,
  story_id BIGINT NULL,
  story_page_id BIGINT NULL,
  user_name VARCHAR(255) NOT NULL,
  email VARCHAR(255) NULL,
  content TEXT NOT NULL,
  is_approved BOOLEAN NOT NULL DEFAULT TRUE,
  created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  deleted_at TIMESTAMP NULL
)
-- ;;
CREATE INDEX IF NOT EXISTS idx_blog_comments_article ON blog_comments (article_id)
-- ;;
CREATE INDEX IF NOT EXISTS idx_blog_comments_story ON blog_comments (story_id)
-- ;;
CREATE INDEX IF NOT EXISTS idx_blog_comments_story_page ON blog_comments (story_page_id)
-- ;;
CREATE TABLE IF NOT EXISTS blog_ratings (
  id BIGSERIAL PRIMARY KEY,
  article_id BIGINT NULL,
  story_id BIGINT NULL,
  ip_address VARCHAR(100) NOT NULL,
  rating INTEGER NOT NULL,
  created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  deleted_at TIMESTAMP NULL
)
-- ;;
CREATE INDEX IF NOT EXISTS idx_blog_ratings_article ON blog_ratings (article_id)
-- ;;
CREATE INDEX IF NOT EXISTS idx_blog_ratings_story ON blog_ratings (story_id)
-- ;;
CREATE INDEX IF NOT EXISTS idx_blog_ratings_ip ON blog_ratings (ip_address)
-- ;;
CREATE TABLE IF NOT EXISTS blog_views (
  id BIGSERIAL PRIMARY KEY,
  article_id BIGINT NULL,
  story_id BIGINT NULL,
  ip_address VARCHAR(100) NOT NULL,
  user_agent VARCHAR(500) NULL,
  referer VARCHAR(500) NULL,
  created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
)
-- ;;
CREATE INDEX IF NOT EXISTS idx_blog_views_article ON blog_views (article_id)
-- ;;
CREATE INDEX IF NOT EXISTS idx_blog_views_story ON blog_views (story_id)
-- ;;
CREATE INDEX IF NOT EXISTS idx_blog_views_ip ON blog_views (ip_address)
-- ;;
CREATE TABLE IF NOT EXISTS providers (
  id BIGSERIAL PRIMARY KEY,
  name VARCHAR(50) NOT NULL,
  display_name VARCHAR(100) NOT NULL,
  is_active BOOLEAN NOT NULL DEFAULT TRUE,
  api_url VARCHAR(255) NOT NULL DEFAULT '',
  config JSONB NULL,
  created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  CONSTRAINT uq_providers_name UNIQUE (name)
)
-- ;;
CREATE TABLE IF NOT EXISTS transactions (
  id BIGSERIAL PRIMARY KEY,
  user_id BIGINT NULL,
  product_id BIGINT NULL,
  product_name VARCHAR(255) NULL,
  product_type VARCHAR(50) NULL,
  customer_no VARCHAR(255) NOT NULL,
  buyer_sku_code VARCHAR(255) NOT NULL,
  order_id VARCHAR(255) NOT NULL,
  transaction_id VARCHAR(255) NULL,
  gross_amount NUMERIC(18,2) NOT NULL DEFAULT 0,
  selling_price NUMERIC(18,2) NOT NULL DEFAULT 0,
  purchase_price NUMERIC(18,2) NOT NULL DEFAULT 0,
  payment_type VARCHAR(255) NULL,
  payment_method_name VARCHAR(255) NULL,
  payment_method_code VARCHAR(255) NULL,
  payment_status VARCHAR(50) NOT NULL DEFAULT 'pending',
  digiflazz_status VARCHAR(50) NOT NULL DEFAULT 'pending',
  status_message VARCHAR(255) NULL,
  quantity INTEGER NOT NULL DEFAULT 1,
  partial_count INTEGER NULL,
  partial_remain INTEGER NULL,
  partial_notified_at TIMESTAMP NULL,
  ref_id VARCHAR(255) NULL,
  serial_number VARCHAR(255) NULL,
  customer_name VARCHAR(255) NULL,
  wa_pembeli VARCHAR(255) NOT NULL,
  email VARCHAR(255) NULL,
  digiflazz_request JSONB NULL,
  digiflazz_response JSONB NULL,
  digiflazz_callback JSONB NULL,
  digiflazz_flag VARCHAR(255) NULL,
  retry_at TIMESTAMP NULL,
  retry_count INTEGER NOT NULL DEFAULT 0,
  last_error_code VARCHAR(10) NULL,
  saldo_debited_at TIMESTAMP NULL,
  digiflazz_sent_at TIMESTAMP NULL,
  next_retry_at TIMESTAMP NULL,
  is_admin BOOLEAN NOT NULL DEFAULT FALSE,
  created_by BIGINT NULL,
  created_by_role VARCHAR(255) NULL,
  admin_note TEXT NULL,
  admin_fee NUMERIC(18,2) NOT NULL DEFAULT 0,
  fee NUMERIC(18,2) NOT NULL DEFAULT 0,
  merchant_fee NUMERIC(18,2) NOT NULL DEFAULT 0,
  application_fee NUMERIC(18,2) NOT NULL DEFAULT 0,
  category_id BIGINT NULL,
  category_name VARCHAR(255) NULL,
  provider_name VARCHAR(255) NULL,
  provider_trx_id VARCHAR(255) NULL,
  provider VARCHAR(50) NOT NULL DEFAULT 'digiflazz',
  phone_number VARCHAR(255) NULL,
  profit NUMERIC(18,2) NULL,
  profit_margin DOUBLE PRECISION NULL,
  midtrans_transaction_id VARCHAR(255) NULL,
  midtrans_order_id VARCHAR(255) NULL,
  midtrans_payment_type VARCHAR(255) NULL,
  midtrans_payment_url VARCHAR(255) NULL,
  midtrans_snap_token VARCHAR(255) NULL,
  midtrans_va VARCHAR(255) NULL,
  midtrans_qr_string VARCHAR(255) NULL,
  midtrans_expiry TIMESTAMP NULL,
  midtrans_response JSONB NULL,
  ipaymu_payment_url VARCHAR(255) NULL,
  ipaymu_session_id VARCHAR(255) NULL,
  ipaymu_reference VARCHAR(255) NULL,
  ipaymu_va VARCHAR(255) NULL,
  ipaymu_qr_string VARCHAR(255) NULL,
  ipaymu_expiry TIMESTAMP NULL,
  ipaymu_response JSONB NULL,
  voucher_code VARCHAR(50) NULL,
  voucher_discount DOUBLE PRECISION NOT NULL DEFAULT 0,
  reminder_count INTEGER NOT NULL DEFAULT 0,
  signature VARCHAR(255) NULL,
  callback_verified BOOLEAN NOT NULL DEFAULT FALSE,
  paid_at TIMESTAMP NULL,
  created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  deleted_at TIMESTAMP NULL,
  CONSTRAINT uq_transactions_order_id UNIQUE (order_id)
)
-- ;;
CREATE INDEX IF NOT EXISTS idx_transactions_user_id ON transactions (user_id)
-- ;;
CREATE INDEX IF NOT EXISTS idx_transactions_product_type ON transactions (product_type)
-- ;;
CREATE INDEX IF NOT EXISTS idx_transactions_customer_no ON transactions (customer_no)
-- ;;
CREATE INDEX IF NOT EXISTS idx_transactions_payment_status ON transactions (payment_status)
-- ;;
CREATE INDEX IF NOT EXISTS idx_transactions_ref_id ON transactions (ref_id)
-- ;;
CREATE INDEX IF NOT EXISTS idx_transactions_category_id ON transactions (category_id)
-- ;;
CREATE INDEX IF NOT EXISTS idx_transactions_ipaymu_reference ON transactions (ipaymu_reference)
-- ;;
CREATE INDEX IF NOT EXISTS idx_transactions_midtrans_transaction_id ON transactions (midtrans_transaction_id)
-- ;;
CREATE INDEX IF NOT EXISTS idx_transactions_provider_trx_id ON transactions (provider_trx_id)
