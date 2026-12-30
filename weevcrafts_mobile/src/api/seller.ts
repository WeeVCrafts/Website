export type CartonPlan = {
  carton_id: number;
  carton_name: string;
  outside_mm: { L: number; W: number; H: number };
  weight_grams: number;
  items: Record<string, number>;
};

export type SellerOrderRow = {
  ID: number;
  Number: string;
  Status: string;
  SellerStage: string;
  Payment?: string;
  TotalCents?: number;
};

export type SellerOrderView = {
  OrderID?: number;
  Number: string;
  Status: string;
  Payment?: string;
  Lines: { ID: number; VariantID: number; Name: string; Quantity: number; CancelledQuantity?: number; Cancelled?: number }[] | null;
  Sellers: {
    SellerID: number;
    Status?: string;
    LifecycleStatus?: string;
    Revision?: number;
    PackingReviewKey?: string;
    PackingPlan?: { plan: CartonPlan; pickup_location?: string }[];
  }[] | null;
  Packages?: {
    ID: number;
    SellerID: number;
    Status: string;
    CancellationRequested?: boolean;
    CancellationNeedsReview?: boolean;
    Items?: {Name:string; SKU:string; Quantity:number}[];
    Scans?: {Location:string; Activity:string; ScannedAt:string; Status:string}[];
    LastScanLocation?: string;
    EstimatedDeliveryAt?: string;
    Courier?: string;
    AWB?: string;
    LabelURL?: string;
    ManifestURL?: string;
    DeliveryMethod?: string;
  }[] | null;
};

export type ProductOption = {
  ID: number;
  Product: string;
  SKU: string;
  Measured: boolean;
};

export type PackagingSetup = {
  Drafts?: { Variant: number; Product: string; SKU: string; Parcel: { WeightGrams: number; LengthCM: number; WidthCM: number; HeightCM: number } }[] | null;
  BoxStarters?: { Name: string; L: number; W: number; H: number; Tare: number; Filler: number; MaxGross: number }[] | null;
  Cartons?: { ID: number; Name: string; Pickup: string; Available?: number | null }[] | null;
  PackingPickups?: string[] | null;
  TotalVariants?: number;
  WrappedVariants?: number;
  MissingVariants?: number;
  Options: ProductOption[] | null;
  Next: number;
};

export type FitResultData = {
  Box: CartonPlan;
  Pickup: string;
  MissingWrap: boolean;
  SeparateOrigins: boolean;
};

export type SellerVariantRow = {
  ID: number;
  ProductID?: number;
  Name: string;
  SKU: string;
  PriceCents: number;
  CostPriceCents?: number | null;
  CompareAtCents?: number;
  HasCompareAt?: boolean;
  Available?: number;
  Reserved?: number;
  Status?: string;
  attributes?: Record<string, string> | null;
  media_id?: number | null;
  image_url?: string;
  sort_order?: number;
  Parcel?: {
    WeightGrams: number;
    LengthCM: number;
    WidthCM: number;
    HeightCM: number;
  };
};

export type SellerDraftVariantInput = {
  Name: string;
  SKU: string;
  PriceCents: number;
  CompareAtCents?: number | null;
  CostPriceCents?: number | null;
  InitialStock: number;
  Attributes?: Record<string, string>;
  Parcel?: {
    WeightGrams: number;
    LengthCM: number;
    WidthCM: number;
    HeightCM: number;
  };
};

export type SellerProductDraft = {
  product_type?: string;
  craft_attributes?: Record<string,string>;
  search_tags?: string[];
  image_url?: string;
  id: number;
  variant_id?: number;
  seller_id?: number;
  slug: string;
  name: string;
  description: string;
  sku: string;
  price_cents: number;
  compare_at_cents: number;
  stock: number;
  status: string;
  category_slug: string;
  category_name: string;
  delivery_label?: string;
  returnable?: boolean;
  customization_required?: boolean;
  return_window_days?: number;
  variant_count?: number;
  price_min_cents?: number;
  price_max_cents?: number;
};

export type InternationalListing = {
  product_id: number;
  product_name?: string;
  seller_name?: string;
  country_code: string;
  status: string;
  export_purchase_price_minor: number;
  export_currency: string;
  retail_price_minor: number;
  retail_currency: string;
  hs_code?: string;
  origin_country?: string;
  materials?: string;
  customs_description?: string;
  dimensions?: { length_mm?: number; width_mm?: number; height_mm?: number; weight_g?: number };
  restricted_item?: boolean;
  restriction_reason?: string;
  delivery_promise_days?: number;
  rejection_reason?: string;
};

export type SellerInventoryRow = {
  image_url?: string;
  VariantID: number;
  ProductID: number;
  ProductName: string;
  SKU: string;
  Status: string;
  AvailableQuantity: number;
  ReservedQuantity: number;
  UpdatedAt?: string;
};

export type SellerReportSummary = {
  OrderCount: number;
  UnitsSold: number;
  GrossSalesCents: number;
  Currency: string;
  PendingOrders: number;
  ProcessingOrders: number;
  ShippedOrders: number;
  DeliveredOrders: number;
};
