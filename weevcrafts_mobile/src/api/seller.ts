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
  return_window_days?: number;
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
