export type CartItem = {
  variant_id: number;
  product_id?: number;
  product_name: string;
  variant_name: string;
  sku?: string;
  image_url?: string;
  quantity: number;
  available: number;
  unit_price_cents?: number;
  line_total_cents: number;
  checkout_blocked?: boolean;
  listing_unavailable?: boolean;
};

export type Cart = {
  id: number;
  items: CartItem[];
  subtotal_cents: number;
  item_count?: number;
};

export type Quote = {
	destination_country?: string;
	currency?: 'INR' | 'USD' | string;
  items?: CartItem[];
  cart_id?: number;
  subtotal_cents: number;
  shipping_cents: number;
  discount_cents?: number;
  total_cents: number;
  cash_due_cents?: number;
  available: boolean;
  shipping_pending?: boolean;
  shipping_support_cents?: number;
	ddp?: {
		currency?: 'INR' | 'USD' | string;
		shipping_minor: number;
		duty_minor: number;
		tax_minor: number;
		brokerage_minor: number;
		total_minor: number;
	};
  delivery_plan_key?: string;
  estimated_arrival?: string;
  policy_revision?: number;
  credit_available_cents?: number;
  credit_cents?: number;
  cart_items_key?: string;
  delivery_options?: { speed: string; shipping_cents: number; transit_days?: number }[];
  delivery_shipments?: {
    variant_id: number;
    shipping_cents?: number;
    transit_days?: number;
    parcel_count?: number;
    maker?: string;
    expedited?: boolean;
    alternative?: { shipping_cents: number; transit_days: number; speed: string };
    parcels?: { contents: string[]; shipping_cents: number; transit_days?: number; arrival?: string }[];
    included_with_variant_id?: number;
    shipping_savings_cents?: number;
  }[];
};

export type Address = {
  id: number;
  recipient_name: string;
  phone: string;
  line1: string;
  line2: string;
  city: string;
  state: string;
  postal_code: string;
  country_code: string;
};

export type CustomerOrder = {
  id: number;
  order_number: string;
  status: string;
  payment_status?: string;
  can_pay?: boolean;
  item_count?: number;
  total_quantity?: number;
  first_item_name?: string;
  first_item_image?: string;
  first_item_seller?: string;
  total_cents: number;
  subtotal_cents?: number;
  shipping_cents?: number;
  discount_cents?: number;
  created_at?: string;
};

export type OrderPackage = {
  id: number;
  seller_id?: number;
  status: string;
  courier?: string;
  awb?: string;
  tracking_url?: string;
  delivery_method?: string;
};

export type OrderDetailResponse = {
  detail: CustomerOrder & {
    items: {
      id?: number;
      product_id?: number;
      variant_id?: number;
      product_name: string;
      variant_name?: string;
      quantity: number;
      sku: string;
      unit_price_cents?: number;
      line_total_cents?: number;
    }[] | null;
    packages?: OrderPackage[];
    shipping_address?: Partial<Address>;
  };
  workspace?: {
    summary?: Record<string, unknown>;
    view?: {
      Number?: string;
      Status?: string;
      Payment?: string;
      NewReturnPolicy?: boolean;
      Invoices?: { ID: number; Number: string; Kind?: string; TotalCents: number }[];
      CreditNotes?: { ID: number; Number: string; TotalCents: number }[];
      Packages?: {
        ID: number;
        SellerID: number;
        Status: string;
        Courier?: string;
        AWB?: string;
        CanCustomerRescheduleNDR?: boolean;
        NDRRequestPending?: boolean;
        LastScanLocation?: string;
        Items?: { order_item_id: number; Name?: string; SKU?: string; Quantity: number }[];
      }[];
      Lines?: {
        ID: number;
        Name?: string;
        Quantity: number;
        Cancelled?: number;
        Refunded?: number;
        CanConfirmOpening?: boolean;
        CanReturn?: boolean;
      }[];
      Claims?: {
        ID: number;
        ItemID?: number;
        Status: string;
        Kind: string;
        Reason: string;
        Resolution?: string;
        AmountCents?: number;
        Evidence?: { ID: number; Filename: string; ContentType: string }[];
      }[];
      Returns?: { ID: number; Status: string; Reason: string }[];
      Cancellations?: { ID: number; Status: string; Reason: string }[];
    };
    requests?: unknown[];
  } | null;
  return?: {
    id: number;
    order_number: string;
    status: string;
    reason: string;
    amount_cents: number;
  } | null;
};

export type CheckoutPlaceResponse = {
  order: CustomerOrder;
  payment_intent: {
    provider: string;
    provider_order_id: string;
    amount_cents: number;
    currency: string;
  } | null;
  payment_mode: string;
  razorpay_key_id: string;
  local_dev_helper: boolean;
};

export type WishlistItem = {
  product_id: number;
  variant_id?: number;
  slug: string;
  name: string;
  brand?: string;
  image_url: string;
  price_cents: number;
  compare_at_cents?: number;
  has_compare_at?: boolean;
  currency?: 'INR' | 'USD' | string;
  available?: number;
};

export type PrivacyCenter = {
  consents?: { purpose: string; granted: boolean; created_at?: string; updated_at?: string }[];
  marketing_enabled?: boolean;
  email_marketing?: boolean;
  requests?: { id: number; type?: string; request_type?: string; status: string; details?: string; created_at?: string }[];
  retention_summary?: string;
};

export type SupportTicket = {
  id: number;
  ticket_number: string;
  order_number?: string;
  subject: string;
  status: string;
  priority: string;
  created_at?: string;
  updated_at?: string;
};

export type SupportMessage = {
  id: number;
  author: string;
  author_role: string;
  body: string;
  created_at: string;
};

export type SupportAttachment = {
  id?: number;
  ID?: number;
  file_name?: string;
  FileName?: string;
  content_type?: string;
  ContentType?: string;
  byte_size?: number;
  ByteSize?: number;
};

export type NotificationItem = {
  id: number;
  kind: string;
  title: string;
  body: string;
  link_url: string;
  unread: boolean;
  created_at: string;
};

export type ActiveSessionItem = {
  id: string;
  user_agent: string;
  ip_address: string;
  created_at: string;
  last_seen_at: string;
  expires_at: string;
  current: boolean;
};

export type CustomerProfile = {
  user_id: number;
  email: string;
  phone: string;
  display_name: string;
  username: string;
  email_verified: boolean;
  phone_verified: boolean;
  has_avatar: boolean;
  has_password?: boolean;
  language?: 'en' | 'hi' | 'te' | string;
};
