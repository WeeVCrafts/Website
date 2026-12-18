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
  Lines: { ID: number; VariantID: number; Name: string; Quantity: number; CancelledQuantity?: number }[] | null;
  Sellers: {
    SellerID: number;
    LifecycleStatus?: string;
    Revision?: number;
    PackingReviewKey?: string;
    PackingPlan?: { plan: CartonPlan; pickup_location?: string }[];
  }[] | null;
  Packages?: {
    ID: number;
    SellerID: number;
    Status: string;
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
