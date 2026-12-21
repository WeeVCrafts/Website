export type OpsDashboard = Record<string, number | string>;

export type OpsSupportTicket = {
  ID: number;
  TicketNumber: string;
  OrderNumber?: string;
  Subject: string;
  Status: string;
  Priority: string;
  CustomerEmail?: string;
  CreatedAt?: string;
};

export type OpsConfirmation = {
  ID: number;
  CaseNumber: string;
  TicketID?: number;
  SellerID?: number;
  SellerName: string;
  Question: string;
  Answer?: string;
  Status: string;
  Outcome?: string;
  CreatedAt?: string;
};

export type OpsOrderRow = {
  ID: number;
  OrderNumber: string;
  Status: string;
  CustomerLabel?: string;
  CustomerEmailMasked?: string;
  PaymentStatus: string;
  FulfillmentStatus?: string;
  TotalCents: number;
  CreatedAt?: string;
};

export type OpsSellerEntry = {
  ID: number;
  OwnerUserID: number;
  DisplayName: string;
  OwnerEmail: string;
  OwnerName: string;
  Status: string;
  CreatedAt?: string;
};

export type OpsManagedProduct = {
  id: number;
  variant_id: number;
  seller_id: number;
  seller_name: string;
  slug: string;
  brand_name: string;
  name: string;
  description: string;
  sku: string;
  price_cents: number;
  compare_at_cents: number;
  stock: number;
  status: string;
  category_slug: string;
  category_name: string;
  returnable?: boolean;
  return_window_days?: number;
};

export type OpsReviewRow = {
  id: number;
  product_name: string;
  product_slug: string;
  author: string;
  rating: number;
  title: string;
  body: string;
  status: string;
  verified_purchase?: boolean;
  seller_name?: string;
  created_at: string;
};

export type OpsInventoryRow = {
  variant_id: number;
  product_id: number;
  product_name: string;
  variant_name: string;
  sku: string;
  seller_name: string;
  available: number;
  reserved: number;
  status: string;
};

export type OpsReturnRow = {
  ID: number;
  OrderNumber: string;
  CustomerEmail?: string;
  AmountCents: number;
  Status: string;
  Reason: string;
  CreatedAt?: string;
};

export type OpsSettlementRow = {
  id: number;
  seller_id: number;
  seller_name: string;
  gross_cents: number;
  commission_cents: number;
  net_cents: number;
  status: string;
  revision: number;
  manual_controls_version: number;
  prepared_by: number;
  approved_by: number;
  bank_reference: string;
  transfer_amount_cents: number;
  payee_holder: string;
  payee_bank: string;
  payee_last4: string;
  payee_routing: string;
  has_payee_evidence: boolean;
  has_transfer_evidence: boolean;
  created_at: string;
};

export type OpsPaymentReview = {
  ID: number;
  OrderNumber: string;
  Status: string;
  Reason?: string;
  AmountCents?: number;
  RefundID?: string;
  ProviderPaymentID?: string;
  Currency?: string;
  OrderStatus?: string;
  ResolutionReason?: string;
  RefundSubmissionState?: string;
  CanApprove?: boolean;
};

export type OpsUserRow = {
  ID: number;
  Username?: string;
  DisplayName: string;
  Email: string;
  Status: string;
  Roles: string[] | null;
  CreatedAt?: string;
  LastActiveAt?: string;
};

export type OpsDeliveryException = {
  OpenedAt?: string;
  OrderID: number;
  OrderNumber: string;
  SellerID: number;
  SellerName?: string;
  Kind: string;
  Status?: string;
  ShipmentStatus?: string;
  AssigneeID?: number;
  AWB?: string;
  Courier?: string;
  Detail?: string;
  UpdatedAt?: string;
  CanCancel?: boolean;
  CanResolve?: boolean;
};

export type OpsInsights = {
  days: number;
  users_total: number;
  suspended_users: number;
  sellers_active: number;
  sellers_pending: number;
  orders_count: number;
  captured_cents: number;
  refunded_cents: number;
  failed_payments: number;
  role_distribution: { label: string; value: number }[];
  revenue_trend: { label: string; value: number }[];
};

export type OpsEmailDelivery = {
  ID: string;
  OrderNumber: string;
  Kind: string;
  ProviderID: string;
  State: string;
  StartedAt: string;
  StateAt: string;
  WorkflowReference: string;
};

export type OpsShippingReadinessItem = {
  VariantID: number;
  ProductID: number;
  SellerID: number;
  Product: string;
  SKU: string;
  Seller: string;
  WeightGrams: number;
  LengthCM: number;
  WidthCM: number;
  HeightCM: number;
  PickupReady: boolean;
  InvoiceReady: boolean;
  TaxReady: boolean;
  Classified: boolean;
  Stock: number;
  Selected: boolean;
  LiveReady: boolean;
  LiveBlocker: string;
};

export type OpsAuditRow = {
  ID: number;
  ActorID: string;
  Action: string;
  ResourceType: string;
  ResourceID: string;
  RequestID: string;
  Metadata: string;
  CreatedAt: string;
};
