import { PackingEditor } from './packing-editor';
import { Amount, CartonDiagram, LinkAction, ProductThumb, StudioState, Trend, UploadReview } from './studio-parts';
import { inventoryPreview } from '@/api/queue';
import { useMutation } from '@tanstack/react-query';
import * as DocumentPicker from 'expo-document-picker';
import { Directory, File, Paths } from 'expo-file-system';
import * as ImagePicker from 'expo-image-picker';
import { router, useLocalSearchParams } from 'expo-router';
import * as Sharing from 'expo-sharing';
import { useEffect, useState } from 'react';
import { Image, Linking, Switch, Text, View } from 'react-native';
import { catalogOrigin, getPublicCategories, productImageURL, type PublicCategory } from '@/api/catalog';
import type { SupportAttachment, SupportMessage, SupportTicket } from '@/api/customer';
import type {
  CartonPlan,
  FitResultData,
  PackagingSetup,
  ProductOption,
  SellerDraftVariantInput,
  SellerInventoryRow,
  SellerOrderRow,
  SellerOrderView,
  SellerProductDraft,
  SellerReportSummary,
  SellerVariantRow,
} from '@/api/seller';
import { makeIdempotencyKey, WorkspaceError } from '@/api/workspace';
import { money } from '@/features/catalog/catalog-grid';
import { ProductMedia } from '@/features/catalog/product-media';
import { hapticError, hapticSuccess } from '@/platform/haptics';
import { StudioRow, openStudio, studioTitle } from './studio';
import { colors, fonts } from '@/ui/theme';
import { useAccount, useWorkspaceQuery } from './session';
import {
  Action,
  Alert,
  Card,
  ChipBar,
  ConfirmActionModal,
  Copy,
  DetailRow,
  Field,
  ReadResult,
  SearchField,
  SectionHeader,
  StepHeader,
  SheetModal,
  StatGrid,
  StatusBadge,
  Subheading,
  statusLabel,
  workspaceStyles,
} from './ui';

function BoxMeasurements({ plan }: { plan: CartonPlan }) {
  const { L, W, H } = plan.outside_mm;
  return (
    <>
      <CartonDiagram dimensions={plan.outside_mm}/>
      <Text style={workspaceStyles.emphasis}>{plan.carton_name || 'Carton'}</Text>
      <Copy>
        Outside {L / 10} × {W / 10} × {H / 10} cm · {plan.weight_grams} g packed
      </Copy>
    </>
  );
}

type OrderQueue = {
  Orders: SellerOrderRow[] | null;
  OrderItems?: Record<number,{Name:string;Quantity:number;ImageURL?:string;PaidCents:number}[]>;
};

export function SellerOverviewScreen() {
  const ordersQuery = useWorkspaceQuery<OrderQueue>('/seller/fulfillment');
  const [days,setDays] = useState<7|30>(7);
  const sales = useWorkspaceQuery<SellerAnalyticsData>(`/seller/analytics?days=${days}`);
  const inventory = useWorkspaceQuery<SellerInventoryRow[]>('/seller/inventory');
  const profile = useWorkspaceQuery<{display_name:string; status:string}>('/seller/profile');
  if(profile.isPending && ordersQuery.isPending) return <>
    <Text accessibilityRole="header" style={studioTitle}>Loading studio</Text>
    {[1,2,3].map(i=><Card key={i}><View style={{height:78,gap:12}}>{[90,60,75].map(width=><View key={width} style={{height:15,width:`${width}%`,backgroundColor:colors.surfaceSoft,borderRadius:8}}/>)}</View></Card>)}
    <Copy>Fetching your latest orders…</Copy>
  </>;
  return (
    <>
      <ReadResult query={profile}>
        {p => <Text accessibilityRole="header" style={studioTitle}>{p.display_name || 'My studio'}</Text>}
      </ReadResult>
      <ReadResult query={sales}>
        {data => <View style={{backgroundColor:colors.forest,borderRadius:20,padding:19,gap:7}}>
          <View style={workspaceStyles.between}>
            <Text style={{color:colors.surface,fontFamily:fonts.body}}>Gross sales</Text>
            <Text accessibilityRole="button" accessibilityLabel="Change sales period"
              style={{color:'#F3D395',fontFamily:fonts.strong}} onPress={()=>setDays(days===7?30:7)}>Last {days} days ⌄</Text>
          </View>
          <View style={workspaceStyles.between}>
            <Text style={{fontFamily:fonts.strong,color:colors.surface,fontSize:30}}>{money(data.gross_cents)}</Text>
            <Trend points={data.trend_cents} small/>
          </View>
          <Text style={{color:colors.surface,fontFamily:fonts.body}}>{data.orders_count} {data.orders_count===1?'order':'orders'} · {data.units_sold} {data.units_sold===1?'unit':'units'} sold</Text>
        </View>}
      </ReadResult>
      <SectionHeader title="Order queue" right={<LinkAction label="View all" onPress={()=>openStudio('fulfillment')}/>}/>
      <ReadResult query={ordersQuery}>
        {data=>{
          const stages=(data.Orders ?? []).map(o=>(o.SellerStage || o.Status || '').toLowerCase());
          const pending=stages.filter(stage=>['placed','pending'].includes(stage)).length;
          const packing=stages.filter(stage=>['accepted','packing'].includes(stage)).length;
          return <Card>
            <StudioRow icon="check-circle" label="Confirm new orders" badge={pending+' new'} warning={pending>0}
              onPress={()=>openStudio('fulfillment',{stage:'placed'})}/>
            <StudioRow icon="package" label="Pack for pickup" badge={packing+(packing===1?' order':' orders')}
              onPress={()=>openStudio('fulfillment',{stage:'prepare'})}/>
          </Card>;
        }}
      </ReadResult>
      <SectionHeader title="Low stock" right={<LinkAction label="Inventory" onPress={()=>openStudio('sellerInventory')}/>}/>
      <ReadResult query={inventory} empty="No inventory yet.">
        {rows=>{
          const low=rows.filter(item=>item.AvailableQuantity<=5).sort((a,b)=>a.AvailableQuantity-b.AvailableQuantity);
          return <Card>{low.length ? low.slice(0,4).map(item=>
            <StudioRow key={item.VariantID} image={item.image_url} icon="box" label={item.ProductName} note={item.SKU} warning
              badge={item.AvailableQuantity>0 ? item.AvailableQuantity+' left':'Sold out'}
              onPress={()=>openStudio('sellerInventory',{sku:item.SKU})}/>) : <Copy>No low stock items.</Copy>}</Card>;
        }}
      </ReadResult>
      {ordersQuery.data?.Orders?.length ? (
        <Card>
          <View style={workspaceStyles.between}>
            <Subheading>Recent orders</Subheading>
            <LinkAction label="See all" onPress={() => openStudio('fulfillment',{stage:'recent'})} />
          </View>
          {ordersQuery.data.Orders.slice(0, 5).map((o, idx) => (
            <View
              key={o.ID}
              style={[
                workspaceStyles.between,
                idx > 0 && { paddingTop: 10, borderTopWidth: 0.5, borderTopColor: colors.border },
              ]}
            >
              <View style={{ flex: 1 }}>
                <Text style={workspaceStyles.emphasis}>{o.Number}</Text>
                <Text style={workspaceStyles.muted}>{statusLabel(o.SellerStage || o.Status)}</Text>
              </View>
              <Action
                label="Open"
                secondary
                compact
                onPress={() =>
                  router.push({
                    pathname: '/workspace/[section]',
                    params: { section: 'fulfillment', orderNumber: o.Number },
                  })
                }
              />
            </View>
          ))}
        </Card>
      ) : null}
    </>
  );
}

type SellerAnalyticsData = {
  trend_cents?: number[];
  days: number;
  gross_cents: number;
  orders_count: number;
  units_sold: number;
  top_products: { name: string; units: number; revenue_cents: number }[];
};

export function SellerAnalyticsScreen() {
  const [days, setDays] = useState<'7' | '30' | '90' | '365'>('30');
  const query = useWorkspaceQuery<SellerAnalyticsData>(`/seller/analytics?days=${days}`);

  return (
    <>
      <ChipBar
        value={days}
        onChange={setDays}
        options={[
          { label: '7 days', value: '7' },
          { label: '30 days', value: '30' },
          { label: '90 days', value: '90' },
          { label: '1 year', value: '365' },
        ]}
      />
      <ReadResult query={query}>
        {(data) => (
          <>
            <StatGrid
              items={[
                { label: `Gross (${data.days}d)`, value: money(data.gross_cents) },
                { label: 'Orders', value: data.orders_count },
                { label: 'Units sold', value: data.units_sold },
              ]}
            />
            <Card>
              <Subheading>Gross sales</Subheading>
              <Trend points={data.trend_cents}/>
              <Copy>Last {data.days} days · {money(data.gross_cents)}</Copy>
            </Card>
            <Card>
              <Subheading>Top handcrafted pieces</Subheading>
              {data.top_products?.length ? (
                data.top_products.map((p, idx) => (
                  <DetailRow
                    key={`${p.name}-${idx}`}
                    label={`${idx + 1}. ${p.name}`}
                    value={`${money(p.revenue_cents)} · ${p.units} sold`}
                  />
                ))
              ) : (
                <Copy>No completed sales in this window yet.</Copy>
              )}
            </Card>
          </>
        )}
      </ReadResult>
    </>
  );
}

function matchesStage(filter:string,order:SellerOrderRow){
  const stage=(order.SellerStage || order.Status || '').toLowerCase();
  if(filter==='prepare') return ['accepted','packing'].includes(stage);
  if(filter==='placed') return ['placed','pending'].includes(stage);
  if(filter==='shipped') return ['shipped','delivered'].includes(stage);
  return filter==='all' || stage===filter;
}

export function SellerFulfillment() {
  const [filters,setFilters] = useState(false);
  const { orderNumber, stage } = useLocalSearchParams<{ orderNumber?: string; stage?: string }>();
  const [stageFilter, setStageFilter] = useState<'all' | 'prepare' | 'placed' | 'accepted' | 'packing' | 'ready_to_ship' | 'shipped'>(stage==='placed'||stage==='prepare'?stage:'all');
  const [search, setSearch] = useState('');
  const query = useWorkspaceQuery<OrderQueue>('/seller/fulfillment');

  if (orderNumber) return <SellerOrderDetail number={orderNumber} />;

  const q = search.trim().toLowerCase();
  const orders = query.data?.Orders ?? [];
  const stages = (['all','placed','accepted','packing','ready_to_ship','shipped','prepare'] as const).map((value,i)=>({
    value,label:['All','New','Accepted','Packing','Ready','Shipped','To pack'][i],
    count:orders.filter(o=>matchesStage(value,o)).length
  }));

  return (
    <>
      <View style={{flexDirection:'row',alignItems:'center',gap:6}}>
        <View style={{flex:1}}><SearchField value={search} onChangeText={setSearch} placeholder="Search order number" accessibilityLabel="Search fulfillment orders" /></View>
        <LinkAction label="Filters" onPress={()=>setFilters(true)}/>
      </View>
      <ChipBar value={stageFilter} onChange={setStageFilter} options={stages}/>
      <SheetModal visible={filters} title="Order filters" onClose={()=>setFilters(false)}>
        {stages.map(option=><StudioRow key={option.value} icon={stageFilter===option.value?'check-circle':'circle'}
          label={option.label} badge={String(option.count)} onPress={()=>{setStageFilter(option.value);setFilters(false);}}/>)}
      </SheetModal>
      <ReadResult query={query}>
        {(data) => {
          const rows = (data.Orders ?? []).filter((o) => {
            return matchesStage(stageFilter,o) && (!q || o.Number.toLowerCase().includes(q));
          });
          if(!rows.length) return <StudioState icon={q?'search':'inbox'} title={q?'No results':'You’re caught up'}
            body={q?'Check the spelling or clear the current filters.':'No orders in this queue.'}
            action={q?'Clear filters':'Show all orders'} onPress={()=>{setStageFilter('all');setSearch('');}}/>;
          return rows.map((order) => (
            <Card key={order.ID}>
              <View style={workspaceStyles.between}>
                <Text style={workspaceStyles.emphasis}>{order.Number}</Text>
                <StatusBadge status={order.SellerStage || order.Status} />
              </View>
              {data.OrderItems?.[order.ID]?.map((line,i)=><View key={i} style={workspaceStyles.between}>
                <ProductThumb path={line.ImageURL}/>
                <View style={{flex:1}}><Text style={workspaceStyles.emphasis}>{line.Name}</Text><Copy>Qty {line.Quantity}</Copy></View>
                <Text style={workspaceStyles.emphasis}>{money(line.PaidCents)}</Text>
              </View>)}
              {data.OrderItems?.[order.ID]?.length ? <DetailRow label="Order value" value={money(data.OrderItems[order.ID].reduce((sum,x)=>sum+x.PaidCents,0))}/> : null}
              {order.TotalCents ? <DetailRow label="Order value" value={money(order.TotalCents)} /> : null}
              <Action
                label="Open fulfillment"
                accessibilityLabel={'View fulfillment ' + order.Number}
                secondary
                compact
                onPress={() =>
                  router.push({
                    pathname: '/workspace/[section]',
                    params: { section: 'fulfillment', orderNumber: order.Number },
                  })
                }
              />
            </Card>
          ));
        }}
      </ReadResult>
    </>
  );
}

type SellerExtendedOrderView = SellerOrderView & {
  Sellers?: (NonNullable<SellerOrderView['Sellers']>[number] & {
    QuotedShippingCents?: number;
    ReadyToShipBy?: string;
    DeliveryMethod?: string;
    PackingTargetDate?: string;
  })[] | null;
};

function SellerOrderDetail({ number }: { number: string }) {
  const { account, request } = useAccount();
  const query = useWorkspaceQuery<SellerExtendedOrderView>(
    '/seller/fulfillment?order_number=' + encodeURIComponent(number),
  );
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [qcOpen, setQcOpen] = useState(false);
  const [rejectOpen, setRejectOpen] = useState(false);
  const [acceptPickupOpen, setAcceptPickupOpen] = useState(false);
  const [selectedPickupId, setSelectedPickupId] = useState<number>(0);
  const [confirmPlanOpen, setConfirmPlanOpen] = useState(false);
  const [packWeight, setPackWeight] = useState('500');
  const [packL, setPackL] = useState('20');
  const [packW, setPackW] = useState('15');
  const [packH, setPackH] = useState('10');
  const [dispatchPkgId, setDispatchPkgId] = useState<number | null>(null);
  const [carrier, setCarrier] = useState('');
  const [tracking, setTracking] = useState('');
  const pickupQuery = useWorkspaceQuery<{ id: number; label: string; contact_name: string; line1: string; city: string; postal_code: string; is_default: boolean }[]>('/seller/pickup-addresses');

  const runAction = async (action: string, extra: Record<string, unknown> = {}) => {
    setBusy(true);
    setError('');
    setNotice('');
    try {
      await request(`/seller/fulfillment/${encodeURIComponent(number)}/action`, {
        method: 'POST',
        body: { Action: action, Key: makeIdempotencyKey(`sel-${action}`), ...extra },
      });
      hapticSuccess();
      setNotice(`Updated: ${statusLabel(action)}`);
      await query.refetch();
    } catch (e) {
      hapticError();
      if (e instanceof WorkspaceError && e.status === 409) {
        setChanged(true);
        setError('Order changed. Check the latest status before taking another action.');
        await query.refetch();
        return;
      }
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const downloadSlip = async (pkgId: number) => {
    if (!account) return;
    setBusy(true);
    setError('');
    try {
      const dir = new Directory(Paths.cache, 'slips');
      dir.create({ intermediates: true, idempotent: true });
      const file = new File(dir, `${number}-pkg-${pkgId}.pdf`);
      const res = await File.downloadFileAsync(
        `${catalogOrigin()}/api/v1/mobile/seller/fulfillment/${encodeURIComponent(number)}/packing-slip/${pkgId}`,
        file,
        { headers: { Authorization: `Bearer ${account.token}` }, idempotent: true },
      );
      if (await Sharing.isAvailableAsync()) {
        await Sharing.shareAsync(res.uri, { mimeType: 'application/pdf' });
      } else {
        setNotice(`Packing slip saved to ${res.uri}`);
      }
    } catch (e) {
      setError((e as Error).message || 'Packing slip unavailable.');
    } finally {
      setBusy(false);
    }
  };

  const [video,setVideo]=useState<{asset:ImagePicker.ImagePickerAsset;pkgId:number}|null>(null);
  const [parcel,setParcel]=useState<{id:number;kind:'slip'|'tracking'}|null>(null);
  const [changed,setChanged]=useState(false);
  const [preparing,setPreparing]=useState(false);
  const chooseVideo = async(pkgId:number)=>{
    try {
      const perm=await ImagePicker.requestMediaLibraryPermissionsAsync();
      if(!perm.granted){setError('Allow photo access to select packing evidence.');return;}
      const picked=await ImagePicker.launchImageLibraryAsync({mediaTypes:['videos'],quality:0.7});
      if(!picked.canceled && picked.assets[0]){setError('');setVideo({asset:picked.assets[0],pkgId});}
    } catch {setError('Cannot open the video picker.');}
  };
  const uploadVideo=async()=>{
    if(!video || busy)return;
    const {asset,pkgId}=video;
    const form = new FormData();
    form.append('package_id', String(pkgId));
    form.append('packing_video', {
      uri: asset.uri,
      name: asset.fileName || 'packing.mp4',
      type: asset.mimeType || 'video/mp4',
    } as unknown as Blob);
    setBusy(true);
    setError('');
    try {
      await request(`/seller/fulfillment/${encodeURIComponent(number)}/packing-video`, {
        method: 'POST',
        body: form,
      });
      hapticSuccess();
      setVideo(null);
      setNotice('Packing video uploaded.');
      await query.refetch();
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  return (
    <>
      <Alert>{error}</Alert>
      <Alert tone="success">{notice}</Alert>
      <ReadResult query={query}>
        {(order) => {
          const sellerRow = order.Sellers?.[0];
          const current=order.Packages?.find(pkg=>pkg.ID===parcel?.id);
          if(changed) return <StudioState icon="refresh-cw" title="Order changed" body="Reload the latest order before packing or handing it over." action="Reload order" onPress={()=>void query.refetch().then(result=>{if(!result.error){setChanged(false);setError('');}})}/>;
          const stage = (sellerRow?.LifecycleStatus || sellerRow?.Status || order.Status || '').toLowerCase();
          const revision = sellerRow?.Revision ?? 0;
          const sellerId = sellerRow?.SellerID ?? 0;
          const reviewKey = sellerRow?.PackingReviewKey ?? '';
          const hold = order.Packages?.some(p=>p.CancellationRequested || p.CancellationNeedsReview);
          const canAccept = stage === 'new' || stage === 'placed' || stage === 'pending';
          const canPack = !hold && (stage === 'accepted' || stage === 'packing');
          const canReady = !hold && stage === 'packing';
          const canReject = stage === 'new' || stage === 'placed' || stage === 'pending' || stage === 'accepted';
          return (
            <>
              <SheetModal visible={!!video} title={error?'Upload interrupted':'Packing video'} onClose={()=>{if(!busy)setVideo(null);}}>
                {video ? <UploadReview asset={video.asset} video failed={!!error} busy={busy} choose={()=>void chooseVideo(video.pkgId)} confirm={()=>void uploadVideo()}>
                  <Copy>Show the items, protective wrapping and sealed carton for package #{video.pkgId}.</Copy>
                  <Alert>{error}</Alert>
                </UploadReview>:null}
              </SheetModal>
              <SheetModal visible={!!current} title={parcel?.kind==='slip'?'Packing slip':'Shipment details'} onClose={()=>setParcel(null)}>
                {current ? <>
                  <Subheading>{order.Number} · Package #{current.ID}</Subheading>
                  <StatusBadge status={current.Status}/>
                  {current.Courier ? <DetailRow label="Carrier" value={current.Courier}/> : null}
                  {current.AWB ? <DetailRow label="AWB" value={current.AWB}/> : null}
                  {parcel?.kind==='slip' ? <>
                    {current.Items?.map((line,i)=><DetailRow key={i} label={line.Name} value={line.Quantity+' × '+line.SKU}/>)}
                    <Copy>Print the official PDF for this package.</Copy>
                    <Alert>{error}</Alert>
                    <Action label="Open PDF" disabled={busy} onPress={()=>void downloadSlip(current.ID)}/>
                  </> : <>
                    {current.Scans?.map((scan,i)=><Card key={i}><Subheading>{scan.Activity || statusLabel(scan.Status)}</Subheading><Copy>{scan.Location} · {new Date(scan.ScannedAt).toLocaleString()}</Copy></Card>)}
                    {!current.Scans?.length ? <Copy>{current.LastScanLocation || 'Waiting for the first courier scan.'}</Copy>:null}
                  </>}
                </>:null}
              </SheetModal>
              <Card>
                <View style={workspaceStyles.between}>
                  <Subheading>{order.Number}</Subheading>
                  <StatusBadge status={stage} />
                </View>
                {sellerRow?.DeliveryMethod ? <DetailRow label="Method" value={statusLabel(sellerRow.DeliveryMethod)} /> : null}
                {sellerRow?.QuotedShippingCents ? <DetailRow label="Shipping" value={money(sellerRow.QuotedShippingCents)} /> : null}
                {sellerRow?.ReadyToShipBy ? <DetailRow label="Ship deadline" value={sellerRow.ReadyToShipBy} /> : null}
                {order.Lines?.some(line=>(line.Cancelled ?? line.CancelledQuantity ?? 0)>0) ? <>
                  <Subheading>Cancelled items</Subheading>
                  {order.Lines.filter(line=>(line.Cancelled ?? line.CancelledQuantity ?? 0)>0).map(line=><DetailRow key={line.ID} label={line.Name} value={String(line.Cancelled ?? line.CancelledQuantity)}/>)}
                  <Copy>Check the remaining quantities before handover.</Copy>
                </>:null}
                {hold ? <Alert>Hold handover. A package cancellation is under review.</Alert> : null}
                {order.Lines?.map((line) => (
                  <DetailRow key={line.ID} label={line.Name} value={`Qty ${line.Quantity} · ${line.Cancelled ?? line.CancelledQuantity ?? 0} cancelled`} />
                ))}
              </Card>

              <Card accent>
                <Subheading>{canPack?'Prepare items':canAccept?'Confirm order':'Order status'}</Subheading>
                <View style={workspaceStyles.row}>
                  {canAccept ? (
                    <>
                      <Action
                        label="Accept order"
                        compact
                        disabled={busy}
                        onPress={() => void runAction('accept', { SellerID: sellerId, Revision: revision })}
                      />
                      <Action
                        label="Accept & lock pickup"
                        secondary
                        compact
                        disabled={busy}
                        onPress={() => {
                          const def = pickupQuery.data?.find((a) => a.is_default) ?? pickupQuery.data?.[0];
                          setSelectedPickupId(def?.id ?? 0);
                          setAcceptPickupOpen(true);
                        }}
                      />
                    </>
                  ) : null}
                  {canPack ? (
                    <>
                      <Action
                        label="Quick pack"
                        secondary
                        compact
                        disabled={busy}
                        onPress={() => setPreparing(true)}
                      />
                      {(reviewKey || (sellerRow?.PackingPlan?.length ?? 0) > 0) ? (
                        <Action
                          label="Confirm carton plan"
                          secondary
                          compact
                          disabled={busy}
                          onPress={() => setConfirmPlanOpen(true)}
                        />
                      ) : null}
                    </>
                  ) : null}
                  {canReady ? (
                    <Action label="Mark ready to ship" compact disabled={busy} onPress={() => setQcOpen(true)} />
                  ) : null}
                  {canReject ? (
                    <Action label="Reject order" danger compact disabled={busy} onPress={() => setRejectOpen(true)} />
                  ) : null}
                </View>
                {!canAccept && !canPack && !canReady && !canReject ? (
                  <Copy>All preparation stages complete ({statusLabel(stage)}).</Copy>
                ) : null}
              </Card>

              <ConfirmActionModal
                visible={preparing && canPack}
                title="Quick pack & verify parcel"
                message="Enter measured carton weight/dimensions and brief QC confirmation (min 10 characters)."
                confirmLabel="Save & pack"
                requireReason
                reasonLabel="QC & wrapping check (min 10 chars)"
                minReasonLength={10}
                busy={busy}
                extraContent={
                  <>
                    <Field label="Weight (grams, min 100)" value={packWeight} onChangeText={setPackWeight} keyboardType="number-pad" />
                    <Field label="Length (cm)" value={packL} onChangeText={setPackL} keyboardType="number-pad" />
                    <Field label="Width (cm)" value={packW} onChangeText={setPackW} keyboardType="number-pad" />
                    <Field label="Height (cm)" value={packH} onChangeText={setPackH} keyboardType="number-pad" />
                  </>
                }
                onCancel={() => setPreparing(false)}
                onConfirm={(qc) => {
                  const wg = Math.max(100, Number(packWeight) || 500);
                  const l = Math.max(1, Number(packL) || 20);
                  const w = Math.max(1, Number(packW) || 15);
                  const h = Math.max(1, Number(packH) || 10);
                  setPreparing(false);
                  void runAction('quick_pack', {
                    SellerID: sellerId,
                    Revision: revision,
                    WeightGrams: wg,
                    Parcel: { WeightGrams: wg, LengthCM: l, WidthCM: w, HeightCM: h },
                    QCEvidence: qc,
                  });
                }}
              />
              <ConfirmActionModal
                visible={confirmPlanOpen && canPack}
                title="Confirm carton plan"
                message="Confirm sealed boxes match checkout estimates and enter QC confirmation (min 10 characters)."
                confirmLabel="Confirm & queue booking"
                requireReason
                reasonLabel="QC evidence (min 10 chars)"
                minReasonLength={10}
                busy={busy}
                onCancel={() => setConfirmPlanOpen(false)}
                onConfirm={(qc) => {
                  setConfirmPlanOpen(false);
                  void runAction('confirm_packing_plan', {
                    SellerID: sellerId,
                    Revision: revision,
                    PackingReviewKey: reviewKey,
                    QCEvidence: qc,
                  });
                }}
              />
              <ConfirmActionModal
                visible={acceptPickupOpen && canAccept}
                title="Accept & lock pickup address"
                message="Choose your dispatch pickup location before confirming the order."
                confirmLabel="Accept order"
                busy={busy}
                extraContent={
                  pickupQuery.data?.length ? (
                    <ChipBar
                      value={String(selectedPickupId)}
                      onChange={(v) => setSelectedPickupId(Number(v))}
                      options={pickupQuery.data.map((a) => ({
                        label: `${a.label || a.city} (${a.postal_code})`,
                        value: String(a.id),
                      }))}
                    />
                  ) : (
                    <Copy>Default studio pickup address will be used.</Copy>
                  )
                }
                onCancel={() => setAcceptPickupOpen(false)}
                onConfirm={() => {
                  setAcceptPickupOpen(false);
                  void runAction('accept_with_pickup', {
                    SellerID: sellerId,
                    Revision: revision,
                    PickupAddressID: selectedPickupId,
                  });
                }}
              />
              {order.Sellers?.flatMap((seller) =>
                (seller.PackingPlan ?? []).map((parcel, index) => (
                  <Card key={seller.SellerID + '-' + index}>
                    <Subheading>Carton plan</Subheading>
                    <BoxMeasurements plan={parcel.plan} />
                    {parcel.pickup_location ? <DetailRow label="Pickup" value={parcel.pickup_location} /> : null}
                    {Object.entries(parcel.plan.items ?? {}).map(([variant, quantity]) => (
                      <Copy key={variant}>
                        {quantity} ×{' '}
                        {order.Lines?.find((line) => String(line.VariantID) === variant)?.Name ??
                          'Variant ' + variant}
                      </Copy>
                    ))}
                  </Card>
                )),
              )}

              {order.Packages?.length ? (
                <Card>
                  <Subheading>Packages & labels ({order.Packages.length})</Subheading>
                  {order.Packages.map((pkg) => (
                    <View key={pkg.ID} style={{ gap: 6, paddingTop: 8, borderTopWidth: 0.5, borderTopColor: colors.border }}>
                      <View style={workspaceStyles.between}>
                        <Text style={workspaceStyles.emphasis}>Package #{pkg.ID}</Text>
                        <StatusBadge status={pkg.Status} />
                      </View>
                      {!hold && ['pickup_scheduled','pickup_booked','pickup scheduled','pickup booked'].includes(pkg.Status.toLowerCase()) ?
                        <StudioState icon="truck" title="Pickup booked" body="Keep the labelled parcel ready for collection."/> : null}
                      {pkg.AWB || pkg.Scans?.length ? <LinkAction label="Shipment details" onPress={()=>setParcel({id:pkg.ID,kind:'tracking'})}/> : null}
                      {pkg.LastScanLocation ? <DetailRow label="Last scan" value={pkg.LastScanLocation}/> : null}
                      {pkg.EstimatedDeliveryAt ? <DetailRow label="Estimated delivery" value={pkg.EstimatedDeliveryAt.slice(0,10)}/> : null}
                      {pkg.AWB ? <DetailRow label="Carrier" value={`${pkg.Courier || 'Courier'} · ${pkg.AWB}`} /> : null}
                      <View style={workspaceStyles.row}>
                        <Action label="Packing slip PDF" secondary compact disabled={busy} onPress={() => setParcel({id:pkg.ID,kind:"slip"})} />
                        <Action label="Packing video" secondary compact disabled={busy} onPress={() => void chooseVideo(pkg.ID)} />
                        {pkg.LabelURL ? (
                          <Action label="Courier label" secondary compact disabled={busy} onPress={() => void Linking.openURL(pkg.LabelURL!)} />
                        ) : null}
                        {pkg.ManifestURL ? (
                          <Action label="Manifest" secondary compact disabled={busy} onPress={() => void Linking.openURL(pkg.ManifestURL!)} />
                        ) : null}
                        {pkg.DeliveryMethod === 'shiprocket' && pkg.Status !== 'delivered' && pkg.Status !== 'cancelled' ? (
                          <Action label="Refresh status" secondary compact disabled={busy} onPress={() => void runAction('refresh_package', { SellerID: sellerId, PackageID: pkg.ID })} />
                        ) : null}
                        {!hold && pkg.DeliveryMethod === 'shiprocket' && (pkg.Status === 'created' || pkg.Status === 'pickup_scheduled') ? (
                          <Action label="Reschedule pickup" secondary compact disabled={busy} onPress={() => void runAction('reschedule_pickup', { SellerID: sellerId, PackageID: pkg.ID })} />
                        ) : null}
                        {!hold && pkg.DeliveryMethod === 'manual' && pkg.Status === 'created' && (stage === 'ready_to_ship' || stage === 'shipped') ? (
                          <Action
                            label="Manual dispatch"
                            compact
                            disabled={busy}
                            onPress={() => {
                              setCarrier('');
                              setTracking('');
                              setDispatchPkgId(pkg.ID);
                            }}
                          />
                        ) : null}
                      </View>
                    </View>
                  ))}
                </Card>
              ) : null}

              <ConfirmActionModal
                visible={qcOpen}
                title="Confirm QC & Ready to Ship"
                message="Enter brief quality-check notes (at least 10 characters) before booking pickup."
                confirmLabel="Mark ready"
                requireReason
                reasonLabel="QC evidence notes"
                minReasonLength={10}
                busy={busy}
                onCancel={() => setQcOpen(false)}
                onConfirm={(qc) => {
                  setQcOpen(false);
                  void runAction('ready', { SellerID: sellerId, Revision: revision, QCEvidence: qc });
                }}
              />
              <ConfirmActionModal
                visible={rejectOpen}
                title="Reject seller order?"
                message="Provide a valid operational reason for rejecting this order."
                confirmLabel="Reject order"
                danger
                requireReason
                minReasonLength={6}
                busy={busy}
                onCancel={() => setRejectOpen(false)}
                onConfirm={(reason) => {
                  setRejectOpen(false);
                  void runAction('reject_order', { SellerID: sellerId, Revision: revision, Reason: reason });
                }}
              />
              <ConfirmActionModal
                visible={dispatchPkgId !== null}
                title={`Manual dispatch · Package #${dispatchPkgId ?? ''}`}
                message="Enter the courier name, tracking number, and dispatch note (min 10 chars)."
                confirmLabel="Save dispatch"
                requireReason
                minReasonLength={10}
                busy={busy}
                extraContent={
                  <>
                    <Field label="Courier / carrier" value={carrier} onChangeText={setCarrier} placeholder="e.g. India Post / DTDC" />
                    <Field label="Tracking / AWB" value={tracking} onChangeText={setTracking} autoCapitalize="characters" />
                  </>
                }
                onCancel={() => setDispatchPkgId(null)}
                onConfirm={(reason) => {
                  if (!dispatchPkgId) return;
                  const pid = dispatchPkgId;
                  setDispatchPkgId(null);
                  void runAction('manual_dispatch', {
                    SellerID: sellerId,
                    PackageID: pid,
                    Carrier: carrier.trim(),
                    Tracking: tracking.trim(),
                    Reason: reason,
                  });
                }}
              />
            </>
          );
        }}
      </ReadResult>
    </>
  );
}

export function PackagingAssistant() {
  const { request } = useAccount();
  const [before, setBefore] = useState(0);
  const [search, setSearch] = useState('');
  const [slot,setSlot]=useState<1|2|null>(null);
  const [first, setFirst] = useState<ProductOption>();
  const [second, setSecond] = useState<ProductOption>();
  const query = useWorkspaceQuery<PackagingSetup>('/seller/packaging' + (before > 0 ? '?before=' + before : ''));
  const fit = useMutation({
    mutationFn: (body: { first_variant_id: number; second_variant_id: number }) =>
      request<FitResultData>('/seller/packaging/fit', { method: 'POST', body }),
    gcTime: 0,
  });

  const q = search.trim().toLowerCase();

  return (
    <>
      <Copy>
        Choose two products (or the same product twice) to check saved carton fit and pickup location compatibility.
      </Copy>
      <Card>
        <StudioRow label="Item 1" icon="box" note={first ? first.Product+' · '+first.SKU:'Choose a variant'} onPress={()=>setSlot(1)}/>
        <StudioRow label="Item 2" icon="box" note={second ? second.Product+' · '+second.SKU:'Choose a variant'} onPress={()=>setSlot(2)}/>
        <View style={workspaceStyles.row}>
          <Action
            label="Check box fit"
            disabled={!first || !second || fit.isPending}
            onPress={() => {
              if (first && second) fit.mutate({ first_variant_id: first.ID, second_variant_id: second.ID });
            }}
          />
          <Action
            label="Clear"
            secondary
            disabled={(!first && !second) || fit.isPending}
            onPress={() => {
              setFirst(undefined);
              setSecond(undefined);
              fit.reset();
            }}
          />
        </View>
        <Alert>{fit.error?.message}</Alert>
        {fit.data ? <FitResult fit={fit.data} /> : null}
      </Card>
      {query.data?.TotalVariants != null ? (
        <PackingEditor setup={query.data} first={first} refresh={() => {fit.reset(); void query.refetch();}} />
      ) : null}
      <Subheading>Choose a variant</Subheading>
      {slot ? <Copy>Choosing item {slot}</Copy> : null}
      <SearchField value={search} onChangeText={setSearch} placeholder="Filter variants by product or SKU" accessibilityLabel="Filter packaging options" />
      <ReadResult query={query}>
        {(data) => {
          const options = (data.Options ?? []).filter(
            (o) => !q || o.Product.toLowerCase().includes(q) || o.SKU.toLowerCase().includes(q),
          );
          return (
            <>
              {!options.length ? <Copy>No product options match.</Copy> : null}
              {options.map((option) => (
                <Action
                  key={option.ID}
                  label={`${option.Product} · ${option.SKU}`}
                  secondary
                  disabled={(!slot && !!second) || fit.isPending}
                  onPress={() => {
                    if(slot===2 || (!slot && first)) setSecond(option);
                    else setFirst(option);
                    setSlot(null);setSearch('');fit.reset();
                  }}
                />
              ))}
              <View style={workspaceStyles.row}>
                {before > 0 ? <Action label="First products" onPress={() => setBefore(0)} secondary /> : null}
                {data.Next > 0 ? <Action label="More products" onPress={() => setBefore(data.Next)} secondary /> : null}
              </View>
            </>
          );
        }}
      </ReadResult>
    </>
  );
}

function FitResult({ fit }: { fit: FitResultData }) {
  if (fit.MissingWrap) return <Copy>Add wrapped item measurements before checking again.</Copy>;
  if (fit.SeparateOrigins) return <StudioState icon="package" title="Separate boxes" body="These products need separate shipments because they have different pickup locations."/>;
  if (!fit.Box?.carton_id) return <StudioState icon="package" title="Separate boxes" body="No saved carton at this pickup location fits both items."/>;
  return (
    <>
      <Subheading>Box fit result</Subheading><StatusBadge status="Fits together" tone="forest"/>
      <BoxMeasurements plan={fit.Box} />
      {fit.Pickup ? <DetailRow label="Pickup" value={fit.Pickup} /> : null}
    </>
  );
}

export function SellerCatalogScreen() {
  const { productId, tab } = useLocalSearchParams<{ productId?: string; tab?: string }>();
  const [statusFilter, setStatusFilter] = useState<'all' | 'active' | 'pending_review' | 'draft' | 'rejected' | 'archived'>('all');
  const [search, setSearch] = useState('');
  const query = useWorkspaceQuery<SellerProductDraft[]>('/seller/products');

  if (productId) return <SellerProductEditor productId={productId} initialTab={tab} />;

  const q = search.trim().toLowerCase();
  const products = (query.data ?? []).map(p=>p.status==='approved'?{...p,status:'active'}:p);

  return (
    <>
      <SectionHeader
        title={statusFilter==='archived'?'Archived listings':'My listings'}
        right={
          <Action
            compact
            label="New listing"
            onPress={() =>
              router.push({ pathname: '/workspace/[section]', params: { section: 'sellerCatalog', productId: 'new' } })
            }
          />
        }
      />
      <ChipBar
        value={statusFilter}
        onChange={setStatusFilter}
        options={[
          { label: 'All', value: 'all', count: products.length },
          { label: 'Active', value: 'active', count: products.filter((p) => p.status === 'active').length },
          { label: 'Pending', value: 'pending_review', count: products.filter((p) => p.status === 'pending_review').length },
          { label: 'Draft', value: 'draft', count: products.filter((p) => p.status === 'draft').length },
          { label: 'Rejected', value:'rejected',count:products.filter(p=>p.status==='rejected').length },
          { label: 'Archived', value: 'archived', count: products.filter((p) => p.status === 'archived').length },
        ]}
      />
      <SearchField value={search} onChangeText={setSearch} placeholder="Find a listing" accessibilityLabel="Search seller listings" />
      <ReadResult query={query} empty="No listings yet. Create your first product draft above.">
        {(items) => {
          const filtered = items.filter((p) => {
            if (statusFilter !== 'all' && p.status !== statusFilter) return false;
            if (!q) return true;
            return (
              p.name.toLowerCase().includes(q) ||
              p.sku.toLowerCase().includes(q) ||
              (p.category_name || p.category_slug).toLowerCase().includes(q)
            );
          });
          if (!filtered.length) {
            return (
              <Card>
                <Subheading>No matching items</Subheading><Copy>Check the spelling or clear the filters.</Copy>
                <Action secondary label="Clear filters" onPress={()=>{setSearch('');setStatusFilter('all');}}/>
              </Card>
            );
          }
          return filtered.map((p) => (
            <Card key={p.id}>
              <View style={workspaceStyles.between}>
                <ProductThumb path={p.image_url}/>
                <Text style={[workspaceStyles.emphasis, { flex: 1 }]}>{p.name}</Text>
                <StatusBadge status={p.status} />
              </View>
              <DetailRow
                label="Price & options"
                value={
                  (p.price_max_cents && p.price_min_cents && p.price_max_cents > p.price_min_cents
                    ? `${money(p.price_min_cents)} – ${money(p.price_max_cents)}`
                    : money(p.price_cents)) +
                  (p.variant_count && p.variant_count > 1 ? ` · ${p.variant_count} variants` : ' · 1 option')
                }
              />
              <DetailRow label="Stock & category" value={`${p.stock} avail · ${p.category_name || p.category_slug}`} />
              <View style={workspaceStyles.row}>
                <Action
                  label="Listing details"
                  secondary
                  compact
                  onPress={() =>
                    router.push({
                      pathname: '/workspace/[section]',
                      params: { section: 'sellerCatalog', productId: String(p.id) },
                    })
                  }
                />
                {p.status !== 'archived' ? (
                  <Action
                    label={p.variant_count && p.variant_count > 1 ? `Variants (${p.variant_count})` : 'Variants'}
                    secondary
                    compact
                    onPress={() =>
                      router.push({
                        pathname: '/workspace/[section]',
                        params: { section: 'sellerCatalog', productId: String(p.id), tab: 'variants' },
                      })
                    }
                  />
                ) : null}
              </View>
            </Card>
          ));
        }}
      </ReadResult>
    </>
  );
}

function SellerProductEditor({ productId, initialTab }: { productId: string; initialTab?: string }) {
  const { account, request } = useAccount();
  const resolvedInitialTab =
    initialTab === 'variants' || initialTab === 'edit' || initialTab === 'photos' ? initialTab : 'details';
  const [page, setPage] = useState<'details' | 'edit' | 'variants' | 'photos' | 'submitted'>(resolvedInitialTab);
  const [photo, setPhoto] = useState<ImagePicker.ImagePickerAsset | null>(null);
  const [decision, setDecision] = useState<'archive' | 'submit' | 'restore' | null>(null);
  const [story, setStoryStep] = useState(false);
  const [showArchivedVariants, setShowArchivedVariants] = useState(false);
  const isNew = productId === 'new';
  const detailQuery = useWorkspaceQuery<{
    product: SellerProductDraft & { preparation_days?: number };
    variants?: SellerVariantRow[] | null;
    media: { id: number; url: string; is_primary: boolean; status: string; content_type?: string }[];
  }>(`/seller/products/${encodeURIComponent(productId)}`, !isNew);

  const [name, setName] = useState<string | null>(null);
  const [categorySlug, setCategorySlug] = useState<string | null>(null);
  const [priceRupees, setPriceRupees] = useState<string | null>(null);
  const [compareRupees, setCompareRupees] = useState<string | null>(null);
  const [sku, setSku] = useState<string | null>(null);
  const [initialVariantName, setInitialVariantName] = useState('');
  const [initialVariantColor, setInitialVariantColor] = useState('');
  const [initialVariantSize, setInitialVariantSize] = useState('');
  const [stagedVariants, setStagedVariants] = useState<SellerDraftVariantInput[]>([]);
  const [stock, setStock] = useState('1');
  const [prepDays, setPrepDays] = useState<string | null>(null);
  const [description, setDescription] = useState<string | null>(null);
  const [returnable, setReturnable] = useState<boolean | null>(null);
  const [returnDays, setReturnDays] = useState<string | null>(null);
  const [categories, setCategories] = useState<PublicCategory[]>([]);

  const [variantModal, setVariantModal] = useState<{
    mode: 'create' | 'edit' | 'draft-create' | 'draft-edit';
    v?: SellerVariantRow;
    draftIdx?: number;
  } | null>(null);
  const [vName, setVName] = useState('');
  const [vSku, setVSku] = useState('');
  const [vColor, setVColor] = useState('');
  const [vSize, setVSize] = useState('');
  const [vPrice, setVPrice] = useState('');
  const [vCompareAt, setVCompareAt] = useState('');
  const [vCost, setVCost] = useState('');
  const [vStock, setVStock] = useState('1');
  const [vMediaId, setVMediaId] = useState<number | null>(null);
  const [vWeight, setVWeight] = useState('');
  const [vLen, setVLen] = useState('');
  const [vWid, setVWid] = useState('');
  const [vHei, setVHei] = useState('');

  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');

  useEffect(() => {
    const controller = new AbortController();
    void getPublicCategories(controller.signal)
      .then((cats) => {
        if (cats.length) setCategories(cats);
      })
      .catch(() => {});
    return () => controller.abort();
  }, []);

  const existing = detailQuery.data?.product;
  const allVariants = detailQuery.data?.variants ?? [];
  const activeVariants = allVariants.filter((v) => v.Status !== 'archived');
  const archivedVariants = allVariants.filter((v) => v.Status === 'archived');
  const multiVariantMode = !isNew && activeVariants.length > 1;
  const effName = name ?? existing?.name ?? '';
  const effCategory = categorySlug ?? existing?.category_slug ?? 'crafts';
  const effPrice = priceRupees ?? (existing ? String(existing.price_cents / 100) : '');
  const effCompare = compareRupees ?? (existing?.compare_at_cents ? String(existing.compare_at_cents / 100) : '');
  const effSku = sku ?? existing?.sku ?? '';
  const effPrepDays = prepDays ?? String(existing?.preparation_days ?? 2);
  const effDesc = description ?? existing?.description ?? '';
  const effReturnable = returnable ?? existing?.returnable ?? isNew;
  const effReturnDays = returnDays ?? String(existing?.return_window_days ?? 7);

  const saveDraft = async (): Promise<number | null> => {
    setBusy(true);
    setError('');
    setNotice('');
    try {
      if (!multiVariantMode) {
        if (!/^\d+(?:\.\d{1,2})?$/.test(effPrice.trim()) || Number(effPrice) <= 0)
          throw new Error('Enter a positive price with up to two decimal places.');
        if (effCompare.trim() && (!/^\d+(?:\.\d{1,2})?$/.test(effCompare.trim()) || Number(effCompare) < Number(effPrice)))
          throw new Error('MRP must be at least the selling price.');
      }
      if (!effDesc.trim()) throw new Error('Add a craft story or description.');
      if (isNew && (!/^\d+$/.test(stock) || Number(stock) > 100000)) throw new Error('Enter stock from 0 to 100,000.');
      if (!/^\d+$/.test(effPrepDays) || (effReturnable && !/^[1-9]\d*$/.test(effReturnDays)))
        throw new Error('Check dispatch and return days.');
      const priceCents = Math.round(Number(effPrice || '0') * 100);
      const compareCents = Number(effCompare) > 0 ? Math.round(Number(effCompare) * 100) : null;
      const initAttrs: Record<string, string> = {};
      if (initialVariantColor.trim()) initAttrs.color = initialVariantColor.trim();
      if (initialVariantSize.trim()) initAttrs.size = initialVariantSize.trim();
      const body: Record<string, unknown> = {
        Name: effName.trim(),
        CategorySlug: effCategory,
        CategoryName: categories.find((c) => c.slug === effCategory)?.name || 'Crafts',
        Description: effDesc.trim(),
        PriceCents: priceCents,
        CompareAtCents: compareCents,
        SKU: effSku.trim(),
        InitialStock: Math.max(0, Number.parseInt(stock || '0', 10) || 0),
        PreparationDays: isNew || prepDays !== null ? Number(effPrepDays) : undefined,
        Returnable: effReturnable,
        ReturnWindowDays: effReturnable ? Math.max(1, Number.parseInt(effReturnDays || '7', 10) || 7) : 0,
        DeliveryLabel: existing?.delivery_label || 'Delivery to serviceable PIN codes in India',
        ProductType: existing?.product_type,
        CraftAttributes: existing?.craft_attributes,
        SearchTags: existing?.search_tags,
        PreserveVariants: multiVariantMode,
      };
      if (isNew) {
        if (initialVariantName.trim()) body.InitialVariantName = initialVariantName.trim();
        if (Object.keys(initAttrs).length) body.InitialVariantAttributes = initAttrs;
        if (stagedVariants.length > 0) {
          const primaryVariant: SellerDraftVariantInput = {
            Name: initialVariantName.trim() || (Object.values(initAttrs).join(' / ') || 'Default variant'),
            SKU: effSku.trim(),
            PriceCents: priceCents,
            CompareAtCents: compareCents,
            InitialStock: Math.max(0, Number.parseInt(stock || '0', 10) || 0),
            Attributes: Object.keys(initAttrs).length ? initAttrs : undefined,
          };
          body.Variants = [primaryVariant, ...stagedVariants];
        }
      }
      if (isNew) {
        const created = await request<SellerProductDraft>('/seller/products', { method: 'POST', body });
        hapticSuccess();
        router.replace({
          pathname: '/workspace/[section]',
          params: { section: 'sellerCatalog', productId: String(created.id) },
        });
        return created.id;
      } else {
        await request(`/seller/products/${encodeURIComponent(productId)}`, { method: 'PATCH', body });
        hapticSuccess();
        setNotice('Listing draft saved.');
        await detailQuery.refetch();
        return Number(productId);
      }
    } catch (e) {
      hapticError();
      setError((e as Error).message);
      return null;
    } finally {
      setBusy(false);
    }
  };

  const choosePhoto=async()=>{
    try {
      const perm=await ImagePicker.requestMediaLibraryPermissionsAsync();
      if(!perm.granted){setError('Allow photo access to select a product image.');return;}
      const picked=await ImagePicker.launchImageLibraryAsync({mediaTypes:['images'],quality:0.85});
      if(!picked.canceled && picked.assets[0]){setError('');setPhoto(picked.assets[0]);}
    } catch {setError('Cannot open the photo picker.');}
  };
  const uploadMedia = async () => {
    const id=Number(productId);
    if(!photo || !id || !account || busy)return;
    const asset=photo;
    setBusy(true);
    setError('');
    try {
      const contentType = asset.mimeType === 'image/png' ? 'image/png' : 'image/jpeg';
      const fileResp = await fetch(asset.uri);
      const blob = await fileResp.blob();
      const uploadMeta = await request<{ id: number; ID?: number }>('/seller/products/media-url', {
        basePath: '/api/v1',
        method: 'POST',
        body: { product_id: id, content_type: contentType, byte_size: blob.size },
      });
      const mediaId = uploadMeta.id || uploadMeta.ID;
      if (!mediaId) throw new Error('Could not start media upload.');

      const putRes = await fetch(`${catalogOrigin()}/api/v1/seller/products/media-upload/${mediaId}`, {
        method: 'PUT',
        headers: {
          Authorization: `Bearer ${account.token}`,
          'Content-Type': contentType,
        },
        body: blob,
      });
      if (!putRes.ok) throw new Error('Image upload failed.');

      await request('/seller/products/media-finalize', {
        basePath: '/api/v1',
        method: 'POST',
        body: { media_id: mediaId },
      });
      hapticSuccess();
      setPhoto(null);setNotice('Product photo uploaded.');
      await detailQuery.refetch();
    } catch (e) {
      hapticError();
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const moveMediaFirst = async (mediaId: number) => {
    const list = detailQuery.data?.media ?? [];
    const ordered = [mediaId, ...list.filter((m) => m.id !== mediaId).map((m) => m.id)];
    setBusy(true);
    setError('');
    try {
      await request('/seller/products/media-reorder', {
        basePath: '/api/v1',
        method: 'POST',
        body: { product_id: Number(productId), media_ids: ordered },
      });
      hapticSuccess();
      await detailQuery.refetch();
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const runLifecycle = async (action: 'submit' | 'archive' | 'restore') => {
    if (isNew) return;
    setBusy(true);
    setError('');
    try {
      await request(`/seller/products/${encodeURIComponent(productId)}/${action}`, {
        method: 'POST',
        body: { reason: `Seller ${action} via mobile studio` },
      });
      hapticSuccess();
      setPage(action==='submit'?'submitted':'details');
      setNotice(`Listing ${action} succeeded.`);
      await detailQuery.refetch();
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const openVariantModal = (mode: 'create' | 'edit' | 'draft-create' | 'draft-edit', v?: SellerVariantRow, draftIdx?: number) => {
    setError('');
    if (mode === 'edit' && v) {
      setVName(v.Name);
      setVSku(v.SKU);
      setVColor(v.attributes?.color ?? '');
      setVSize(v.attributes?.size ?? '');
      setVPrice(String(v.PriceCents / 100));
      setVCompareAt(v.CompareAtCents && v.CompareAtCents > 0 ? String(v.CompareAtCents / 100) : '');
      setVCost(v.CostPriceCents != null ? String(v.CostPriceCents / 100) : '');
      setVStock(String(v.Available ?? 0));
      setVMediaId(v.media_id ?? null);
      setVWeight(v.Parcel?.WeightGrams ? String(v.Parcel.WeightGrams) : '');
      setVLen(v.Parcel?.LengthCM ? String(v.Parcel.LengthCM) : '');
      setVWid(v.Parcel?.WidthCM ? String(v.Parcel.WidthCM) : '');
      setVHei(v.Parcel?.HeightCM ? String(v.Parcel.HeightCM) : '');
    } else if (mode === 'draft-edit' && draftIdx !== undefined && stagedVariants[draftIdx]) {
      const dv = stagedVariants[draftIdx];
      setVName(dv.Name);
      setVSku(dv.SKU);
      setVColor(dv.Attributes?.color ?? '');
      setVSize(dv.Attributes?.size ?? '');
      setVPrice(String(dv.PriceCents / 100));
      setVCompareAt(dv.CompareAtCents ? String(dv.CompareAtCents / 100) : '');
      setVCost(dv.CostPriceCents != null ? String(dv.CostPriceCents / 100) : '');
      setVStock(String(dv.InitialStock));
      setVMediaId(null);
      setVWeight(dv.Parcel?.WeightGrams ? String(dv.Parcel.WeightGrams) : '');
      setVLen(dv.Parcel?.LengthCM ? String(dv.Parcel.LengthCM) : '');
      setVWid(dv.Parcel?.WidthCM ? String(dv.Parcel.WidthCM) : '');
      setVHei(dv.Parcel?.HeightCM ? String(dv.Parcel.HeightCM) : '');
    } else {
      setVName('');
      setVSku('');
      setVColor('');
      setVSize('');
      setVPrice(effPrice);
      setVCompareAt(effCompare);
      setVCost('');
      setVStock('5');
      setVMediaId(null);
      setVWeight('');
      setVLen('');
      setVWid('');
      setVHei('');
    }
    setVariantModal({ mode, v, draftIdx });
  };

  const saveVariant = async () => {
    if (!variantModal) return;
    if (!/^\d+(?:\.\d{1,2})?$/.test(vPrice.trim()) || Number(vPrice) <= 0) {
      setError('Enter a positive selling price with up to two decimal places.');
      return;
    }
    const cents = Math.round(Number(vPrice) * 100);
    let compareAtCents: number | null = null;
    if (vCompareAt.trim()) {
      if (!/^\d+(?:\.\d{1,2})?$/.test(vCompareAt.trim()) || Number(vCompareAt) < Number(vPrice)) {
        setError('Compare-at MRP must be at least the selling price.');
        return;
      }
      if (Number(vCompareAt) > 0) compareAtCents = Math.round(Number(vCompareAt) * 100);
    }
    let costCents: number | null = null;
    if (vCost.trim()) {
      if (!/^\d+(?:\.\d{1,2})?$/.test(vCost.trim()) || Number(vCost) < 0) {
        setError('Unit cost must be a valid non-negative rupee amount.');
        return;
      }
      costCents = Math.round(Number(vCost) * 100);
    }
    const isCreate = variantModal.mode === 'create' || variantModal.mode === 'draft-create';
    if (isCreate && (!/^\d+$/.test(vStock) || Number(vStock) > 100000)) {
      setError('Stock must be a whole number between 0 and 100,000.');
      return;
    }
    const isDraftMode = variantModal.mode === 'draft-create' || variantModal.mode === 'draft-edit';
    if (!vName.trim() && !vColor.trim() && !vSize.trim()) {
      setError('Enter an option name or colour/size attribute.');
      return;
    }
    if (!isDraftMode && !vSku.trim()) {
      setError('SKU is required.');
      return;
    }
    let parcel: SellerDraftVariantInput['Parcel'] | undefined;
    if (vWeight.trim() || vLen.trim() || vWid.trim() || vHei.trim()) {
      const w = Number.parseInt(vWeight, 10);
      const l = Number.parseInt(vLen, 10);
      const wi = Number.parseInt(vWid, 10);
      const h = Number.parseInt(vHei, 10);
      if (!w || w < 100 || w > 50000 || !l || l < 1 || l > 200 || !wi || wi < 1 || wi > 200 || !h || h < 1 || h > 200) {
        setError('Enter packed weight (100–50000g) and all three dimensions (1–200cm).');
        return;
      }
      parcel = { WeightGrams: w, LengthCM: l, WidthCM: wi, HeightCM: h };
    }
    const attrs: Record<string, string> = {};
    if (vColor.trim()) attrs.color = vColor.trim();
    if (vSize.trim()) attrs.size = vSize.trim();
    const resolvedName = vName.trim() || [attrs.color, attrs.size].filter(Boolean).join(' / ');

    if (isDraftMode) {
      const draftItem: SellerDraftVariantInput = {
        Name: resolvedName,
        SKU: vSku.trim().toUpperCase(),
        PriceCents: cents,
        CompareAtCents: compareAtCents,
        CostPriceCents: costCents,
        InitialStock: Math.max(0, Number.parseInt(vStock || '0', 10) || 0),
        Attributes: Object.keys(attrs).length ? attrs : undefined,
        Parcel: parcel,
      };
      setStagedVariants((prev) =>
        variantModal.mode === 'draft-edit' && variantModal.draftIdx !== undefined
          ? prev.map((item, idx) => (idx === variantModal.draftIdx ? draftItem : item))
          : [...prev, draftItem],
      );
      hapticSuccess();
      setVariantModal(null);
      setError('');
      return;
    }

    setBusy(true);
    setError('');
    try {
      const body: Record<string, unknown> = {
        Name: resolvedName,
        SKU: vSku.trim(),
        PriceCents: cents,
        CompareAtCents: compareAtCents,
        CostPriceCents: costCents,
        InitialStock: Math.max(0, Number.parseInt(vStock || '0', 10) || 0),
        Attributes: attrs,
        MediaID: vMediaId,
        Parcel: parcel ?? null,
      };
      if (variantModal.mode === 'create') {
        await request(`/seller/products/${encodeURIComponent(productId)}/variants`, { method: 'POST', body });
      } else if (variantModal.v) {
        await request(`/seller/products/${encodeURIComponent(productId)}/variants/${variantModal.v.ID}`, {
          method: 'PATCH',
          body,
        });
      }
      hapticSuccess();
      setVariantModal(null);
      setNotice('Variant saved.');
      await detailQuery.refetch();
    } catch (e) {
      hapticError();
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const archiveVariant = async (vid: number) => {
    setBusy(true);
    setError('');
    try {
      await request(`/seller/products/${encodeURIComponent(productId)}/variants/${vid}`, { method: 'DELETE' });
      hapticSuccess();
      setNotice('Variant archived.');
      await detailQuery.refetch();
    } catch (e) {
      hapticError();
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const restoreVariant = async (vid: number) => {
    setBusy(true);
    setError('');
    try {
      await request(`/seller/products/${encodeURIComponent(productId)}/variants/${vid}/restore`, { method: 'POST' });
      hapticSuccess();
      setNotice('Variant restored.');
      await detailQuery.refetch();
    } catch (e) {
      hapticError();
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  if(!isNew && !existing) return <ReadResult query={detailQuery}>{()=> <Copy>Listing unavailable.</Copy>}</ReadResult>;
  return (<>
      <Alert>{error}</Alert>
      <Alert tone="success">{notice}</Alert>
      {existing && page==='submitted' ? <StudioState icon="check-circle" title="Listing submitted" body="We’ll review the saved listing before publishing it." action="Listing details" onPress={()=>setPage('details')}/>:null}
      {existing && page!=='submitted' ? <>
        <Subheading>{page==='details'?'Listing details':existing.name}</Subheading>
        <ChipBar value={page} onChange={setPage} options={[
          {value:'details',label:'Details'},{value:'edit',label:'Edit listing'},{value:'variants',label:'Variants'},{value:'photos',label:'Photos'}
        ]}/>
        {page==='details'?<Card>
          {detailQuery.data?.media?.[0]?.url || existing.image_url ? <ProductMedia path={detailQuery.data?.media?.[0]?.url || existing.image_url || ''}/> : null}
          <View style={workspaceStyles.between}><Subheading>{existing.name}</Subheading><StatusBadge status={existing.status}/></View>
          <DetailRow label="Category" value={existing.category_name || existing.category_slug}/>
          <DetailRow label="SKU" value={existing.sku}/>
          <DetailRow label="Price" value={money(existing.price_cents)}/>
          <DetailRow label="Available" value={String(existing.stock)}/>
          <Action label="Edit listing" onPress={()=>setPage('edit')}/>
        </Card>:null}
      </>:null}
      {isNew || page==='edit' ?
      <Card>
        {isNew ? <StepHeader step={story?2:1} total={2} title={story?'Craft story':'New listing'}/> : <Subheading>Edit listing</Subheading>}
        {!story ? <>
        <Field label="Product title" value={effName} onChangeText={setName} />
        {categories.length > 0 ? (
          <ChipBar
            value={effCategory}
            onChange={setCategorySlug}
            options={categories.map((c) => ({ label: c.name, value: c.slug }))}
          />
        ) : (
          <Field label="Category slug" value={effCategory} onChangeText={setCategorySlug} />
        )}
        {multiVariantMode ? (
          <Card accent>
            <Subheading>Multi-variant pricing active</Subheading>
            <Copy>This listing has {activeVariants.length} active options. Edit per-option prices and SKUs in the Variants tab.</Copy>
            <Action compact secondary label="Manage Variants" onPress={() => setPage('variants')} />
          </Card>
        ) : (
          <>
            <Field label="Price (₹)" value={effPrice} onChangeText={setPriceRupees} keyboardType="numeric" />
            <Field label="Compare-at MRP (₹ optional)" value={effCompare} onChangeText={setCompareRupees} keyboardType="numeric" />
            <Field label="SKU (optional)" value={effSku} onChangeText={setSku} autoCapitalize="characters" />
          </>
        )}
        {isNew ? (
          <>
            <Field label="Initial stock" value={stock} onChangeText={setStock} keyboardType="number-pad" />
            <Field label="Primary option name (optional)" value={initialVariantName} onChangeText={setInitialVariantName} placeholder="e.g. Royal Maroon / 6.2m" />
            <Field label="Primary colour / finish (optional)" value={initialVariantColor} onChangeText={setInitialVariantColor} placeholder="e.g. Royal Maroon" />
            <Field label="Primary size / spec (optional)" value={initialVariantSize} onChangeText={setInitialVariantSize} placeholder="e.g. 6.2m / M" />
          </>
        ) : null}
        <Field label="Dispatch prep days" value={effPrepDays} onChangeText={setPrepDays} keyboardType="number-pad" />
        {isNew ? (
          <Card>
            <SectionHeader
              title={`Extra variant options (${stagedVariants.length})`}
              right={<Action compact secondary label="Add variant" onPress={() => openVariantModal('draft-create')} />}
            />
            {stagedVariants.length ? (
              stagedVariants.map((sv, idx) => (
                <View key={`staged-${idx}`} style={{ gap: 6, paddingTop: 8, borderTopWidth: 0.5, borderTopColor: colors.border }}>
                  <DetailRow label={`${sv.Name}${sv.SKU ? ` (${sv.SKU})` : ''}`} value={`${money(sv.PriceCents)} · ${sv.InitialStock} avail`} />
                  <View style={workspaceStyles.row}>
                    <Action compact secondary label="Edit" onPress={() => openVariantModal('draft-edit', undefined, idx)} />
                    <Action
                      compact
                      danger
                      label="Remove"
                      onPress={() => setStagedVariants((prev) => prev.filter((_, i) => i !== idx))}
                    />
                  </View>
                </View>
              ))
            ) : (
              <Copy>Add extra colours, sizes, or weaves before saving your first draft.</Copy>
            )}
          </Card>
        ) : null}
        {isNew ? <Action label="Continue" disabled={!effName.trim() || !(Number(effPrice)>0)} onPress={()=>setStoryStep(true)}/> : null}
        </> : null}
        {!isNew || story ? <>
        {isNew ? <Action compact secondary label="Edit listing details" onPress={()=>setStoryStep(false)}/> : null}
        <Field label="Craft story & description"  value={effDesc} onChangeText={setDescription} multiline />
        <View style={workspaceStyles.between}>
          <Text style={workspaceStyles.emphasis}>Returnable craft item</Text>
          <Switch value={effReturnable} onValueChange={setReturnable} trackColor={{ true: colors.forest }} />
        </View>
        {effReturnable ? (
          <Field label="Return window (days)" value={effReturnDays} onChangeText={setReturnDays} keyboardType="number-pad" />
        ) : null}
        <Action label={busy ? 'Saving…' : 'Save draft'} disabled={busy || !effName.trim()} onPress={() => void saveDraft()} />
        </> : null}
      </Card>:null}

      {!isNew ? (
        <>
          {page==='variants'?<Card>
            <SectionHeader
              title={`Variants (${activeVariants.length} active)`}
              right={
                <Action
                  compact
                  secondary
                  label="Add variant"
                  onPress={() => openVariantModal('create')}
                />
              }
            />
            {activeVariants.length ? (
              activeVariants.map((v) => (
                <View key={v.ID} style={{ gap: 6, paddingTop: 10, borderTopWidth: 0.5, borderTopColor: colors.border }}>
                  <View style={workspaceStyles.between}>
                    {v.image_url ? <ProductThumb path={v.image_url} /> : null}
                    <View style={{ flex: 1 }}>
                      <Text style={workspaceStyles.emphasis}>{v.Name}</Text>
                      <Copy>
                        SKU: {v.SKU}
                        {v.attributes?.color ? ` · ${v.attributes.color}` : ''}
                        {v.attributes?.size ? ` · ${v.attributes.size}` : ''}
                      </Copy>
                    </View>
                    <StatusBadge status={v.Status || 'active'} />
                  </View>
                  <DetailRow
                    label="Price"
                    value={
                      money(v.PriceCents) +
                      (v.CompareAtCents && v.CompareAtCents > v.PriceCents ? ` (MRP ${money(v.CompareAtCents)})` : '')
                    }
                  />
                  <DetailRow label="Stock" value={`${v.Available ?? 0} avail · ${v.Reserved ?? 0} reserved`} />
                  <View style={workspaceStyles.row}>
                    <Action compact secondary label="Edit" onPress={() => openVariantModal('edit', v)} />
                    <Action
                      compact
                      secondary
                      label="Stock"
                      onPress={() => openStudio('sellerInventory', { sku: v.SKU })}
                    />
                    <Action compact danger label="Archive" disabled={busy} onPress={() => void archiveVariant(v.ID)} />
                  </View>
                </View>
              ))
            ) : (
              <Copy>Single default SKU active.</Copy>
            )}
            {archivedVariants.length > 0 ? (
              <View style={{ gap: 8, paddingTop: 10, borderTopWidth: 0.5, borderTopColor: colors.border }}>
                <Action
                  compact
                  secondary
                  label={`${showArchivedVariants ? 'Hide' : 'Show'} archived options (${archivedVariants.length})`}
                  onPress={() => setShowArchivedVariants((prev) => !prev)}
                />
                {showArchivedVariants
                  ? archivedVariants.map((v) => (
                      <View key={v.ID} style={{ gap: 6, paddingTop: 8, opacity: 0.85 }}>
                        <View style={workspaceStyles.between}>
                          <Text style={workspaceStyles.emphasis}>{v.Name} ({v.SKU})</Text>
                          <StatusBadge status="archived" />
                        </View>
                        <DetailRow label="Saved price" value={money(v.PriceCents)} />
                        <Action compact secondary label="Restore" disabled={busy} onPress={() => void restoreVariant(v.ID)} />
                      </View>
                    ))
                  : null}
              </View>
            ) : null}
          </Card>:null}

          {page==='photos'?<Card>
            <Subheading>Product photos</Subheading>
            {detailQuery.data?.media?.map((m, idx) => (
              <View key={m.id} style={{ gap: 6 }}>
                {productImageURL(m.url) ? <ProductMedia path={m.url} /> : null}
                <View style={workspaceStyles.between}>
                  <StatusBadge status={m.is_primary ? 'primary' : m.status} />
                  <View style={workspaceStyles.row}>
                    {idx > 0 ? (
                      <Action compact secondary label="Move first" disabled={busy} onPress={() => void moveMediaFirst(m.id)} />
                    ) : null}
                    {!m.is_primary ? (
                      <Action
                        label="Set primary"
                        secondary
                        compact
                        onPress={() => {
                          void request('/seller/products/media-primary', {
                            basePath: '/api/v1',
                            method: 'POST',
                            body: { product_id: Number(productId), media_id: m.id },
                          }).then(() => detailQuery.refetch()).catch((e:Error)=>setError(e.message));
                        }}
                      />
                    ) : null}
                  </View>
                </View>
              </View>
            ))}
            <Action label="Upload photo" secondary disabled={busy} onPress={() => void choosePhoto()} />
          </Card>:null}
          {page==='details' || page==='photos'?<Card>
            <View style={workspaceStyles.row}>
              {existing?.status !== 'approved' && existing?.status !== 'pending_review' && existing?.status !== 'archived' ? (
                <Action label="Submit for review" disabled={busy} onPress={() => setDecision('submit')} />
              ) : null}
              {existing?.status !== 'archived' ? (
                <Action label="Archive" danger compact disabled={busy} onPress={() => setDecision('archive')} />
              ) : (
                <Action label="Restore" compact disabled={busy} onPress={() => setDecision('restore')} />
              )}
            </View>
          </Card>:null}
        </>
      ) : null}

      <SheetModal title={error?'Upload interrupted':'Upload photo'} visible={!!photo} onClose={()=>{if(!busy)setPhoto(null);}}>
        {photo ? <UploadReview asset={photo} failed={!!error} busy={busy} choose={()=>void choosePhoto()} confirm={()=>void uploadMedia()}><Alert>{error}</Alert></UploadReview>:null}
      </SheetModal>
      <ConfirmActionModal visible={decision!==null}
        title={decision==='archive'?'Archive listing?':decision==='submit'?'Review listing':'Restore listing?'}
        message={decision==='submit' ? 'Submit the saved listing for review? Unsaved edits will be excluded.' : decision==='archive' ? 'This listing will leave your active catalog.' : 'Return this listing to your catalog?'}
        extraContent={existing ? <Card><Subheading>{existing.name}</Subheading>
          <DetailRow label="Saved price" value={money(existing.price_cents)}/>
          <DetailRow label="Available stock" value={String(existing.stock)}/>
          <DetailRow label="Variants" value={activeVariants.length || (detailQuery.data?.variants?.length ?? 0)}/>
          <DetailRow label="Photos" value={detailQuery.data?.media?.length ?? 0}/>
          <DetailRow label="Returns" value={existing.returnable ? (existing.return_window_days ?? 7)+' days':'Non-returnable'}/></Card>:null}
        confirmLabel={decision==='submit'?'Submit for review':decision==='archive'?'Archive':'Restore'}
        danger={decision==='archive'} busy={busy} onCancel={()=>setDecision(null)}
        onConfirm={()=>{if(decision) void runLifecycle(decision);setDecision(null);}}/>
      <SheetModal
        visible={variantModal !== null}
        title={
          variantModal?.mode === 'create' || variantModal?.mode === 'draft-create'
            ? 'Add product variant'
            : 'Edit variant'
        }
        onClose={() => setVariantModal(null)}
      >
        <Field label="Variant name *" value={vName} onChangeText={setVName} placeholder="e.g. Natural Indigo 2m" />
        <Field
          label={variantModal?.mode === 'draft-create' || variantModal?.mode === 'draft-edit' ? 'SKU (optional)' : 'SKU *'}
          value={vSku}
          onChangeText={setVSku}
          autoCapitalize="characters"
        />
        <Field label="Colour / finish (optional)" value={vColor} onChangeText={setVColor} placeholder="e.g. Natural Indigo" />
        <Field label="Size / spec (optional)" value={vSize} onChangeText={setVSize} placeholder="e.g. 2m / Medium" />
        <Field label="Selling price (₹) *" value={vPrice} onChangeText={setVPrice} keyboardType="numeric" />
        <Field label="Compare-at MRP (₹ optional)" value={vCompareAt} onChangeText={setVCompareAt} keyboardType="numeric" />
        <Field label="Your unit cost (₹ optional)" value={vCost} onChangeText={setVCost} keyboardType="numeric" />
        {variantModal?.mode === 'create' || variantModal?.mode === 'draft-create' ? (
          <Field label="Initial stock" value={vStock} onChangeText={setVStock} keyboardType="number-pad" />
        ) : (
          <Copy>Adjust live stock in Inventory to record an audit reason.</Copy>
        )}
        {!isNew && (detailQuery.data?.media?.filter((m) => !m.content_type || m.content_type.startsWith('image/')).length ?? 0) > 0 ? (
          <View style={{ gap: 6 }}>
            <Text style={workspaceStyles.emphasis}>Linked photo (optional)</Text>
            <ChipBar
              value={vMediaId ? String(vMediaId) : ''}
              onChange={(val) => setVMediaId(val ? Number(val) : null)}
              options={[
                { label: 'Default cover', value: '' },
                ...(detailQuery.data?.media ?? [])
                  .filter((m) => !m.content_type || m.content_type.startsWith('image/'))
                  .map((m, idx) => ({
                    label: m.is_primary ? `Photo ${idx + 1} (Cover)` : `Photo ${idx + 1}`,
                    value: String(m.id),
                  })),
              ]}
            />
          </View>
        ) : null}
        <Field label="Packed weight (g, optional)" value={vWeight} onChangeText={setVWeight} keyboardType="number-pad" placeholder="e.g. 450" />
        <View style={workspaceStyles.row}>
          <View style={{ flex: 1 }}><Field label="Length (cm)" value={vLen} onChangeText={setVLen} keyboardType="number-pad" placeholder="24" /></View>
          <View style={{ flex: 1 }}><Field label="Width (cm)" value={vWid} onChangeText={setVWid} keyboardType="number-pad" placeholder="18" /></View>
          <View style={{ flex: 1 }}><Field label="Height (cm)" value={vHei} onChangeText={setVHei} keyboardType="number-pad" placeholder="10" /></View>
        </View>
        <Alert>{error}</Alert>
        <Action label={busy ? 'Saving…' : 'Save variant'} disabled={busy} onPress={() => void saveVariant()} />
      </SheetModal>
    </>
  );
}

export function SellerInventoryScreen() {
  const { request } = useAccount();
  const query = useWorkspaceQuery<SellerInventoryRow[]>('/seller/inventory');
  const [filter, setFilter] = useState<'all' | 'low' | 'out'>('all');
  const {sku} = useLocalSearchParams<{sku?:string}>();
  const [search,setSearch] = useState(typeof sku==='string'?sku:'');
  const [receipt,setReceipt]=useState<{name:string;before:number;after:number;reason:string}|null>(null);
  const [adjustItem, setAdjustItem] = useState<SellerInventoryRow | null>(null);
  const [delta, setDelta] = useState('1');
  const [reason, setReason] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');

  const preview = adjustItem ? inventoryPreview(adjustItem.AvailableQuantity, delta) : null;
  const applyAdjust = async () => {
    if (!adjustItem || busy) return;
    if (!preview || reason.trim().length < 3 || reason.trim().length > 500) {
      setError('Enter a valid adjustment and a reason of 3 to 500 characters.');
      return;
    }
    const num = preview.delta;
    setBusy(true);
    setError('');
    try {
      await request('/seller/inventory/adjust', {
        headers: { 'X-Expected-Stock': String(adjustItem.AvailableQuantity) },
        method: 'POST',
        body: { VariantID: adjustItem.VariantID, Delta: num, Reason: reason.trim() },
      });
      hapticSuccess();
      setReceipt({name:adjustItem.ProductName,before:adjustItem.AvailableQuantity,after:preview.after,reason:reason.trim()});
      setNotice(`Adjusted ${adjustItem.SKU} by ${num > 0 ? `+${num}` : num}.`);
      setAdjustItem(null);
      setDelta('1');
      setReason('');
      await query.refetch();
    } catch (e) {
      hapticError();
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const q = search.trim().toLowerCase();
  const rows = query.data ?? [];

  return (
    <>
      <ChipBar
        value={filter}
        onChange={setFilter}
        options={[
          { label: 'All SKUs', value: 'all', count: rows.length },
          {
            label: 'Low stock',
            value: 'low',
            count: rows.filter((r) => r.AvailableQuantity > 0 && r.AvailableQuantity <= 5).length,
          },
          { label: 'Out', value: 'out', count: rows.filter((r) => r.AvailableQuantity <= 0).length },
        ]}
      />
      <SearchField value={search} onChangeText={setSearch} placeholder="Filter by product or SKU" accessibilityLabel="Search seller inventory" />
      <Alert>{error}</Alert>
      <Alert tone="success">{notice}</Alert>
      <ReadResult query={query} empty="No inventory records yet.">
        {(items) => {
          const filtered = items.filter((item) => {
            if (filter === 'low' && (item.AvailableQuantity <= 0 || item.AvailableQuantity > 5)) return false;
            if (filter === 'out' && item.AvailableQuantity > 0) return false;
            if (!q) return true;
            return item.ProductName.toLowerCase().includes(q) || item.SKU.toLowerCase().includes(q);
          });
          if (!filtered.length) {
            return (
              <Card>
                <Subheading>No matching items</Subheading><Action label="Clear filters" onPress={()=>{setSearch('');setFilter('all');}}/>
              </Card>
            );
          }
          return filtered.map((item) => (
            <Card key={item.VariantID}>
              <View style={workspaceStyles.between}>
                <ProductThumb path={item.image_url}/>
                <Text style={[workspaceStyles.emphasis, { flex: 1 }]}>{item.ProductName}</Text>
                <StatusBadge
                  status={item.AvailableQuantity <= 0 ? 'out_of_stock' : item.AvailableQuantity <= 5 ? 'low_stock' : item.Status}
                  tone={item.AvailableQuantity <= 5 ? 'clay' : undefined}
                />
              </View>
              <DetailRow label="SKU" value={item.SKU} />
              <DetailRow label="Stock" value={`${item.AvailableQuantity} available · ${item.ReservedQuantity} reserved`} />
              <Action
                label="Adjust stock"
                secondary
                compact
                onPress={() => {
                  setAdjustItem(item);
                  setDelta('1');
                  setReason('');
                  setError('');
                }}
              />
            </Card>
          ));
        }}
      </ReadResult>

      <SheetModal visible={!!receipt} title="Stock updated" onClose={()=>setReceipt(null)}>
        {receipt ? <><Subheading>{receipt.name}</Subheading><DetailRow label="Previous stock" value={receipt.before}/><DetailRow label="Adjustment" value={receipt.after-receipt.before}/><DetailRow label="Available now" value={receipt.after}/><DetailRow label="Reason" value={receipt.reason}/><Action label="Back to inventory" onPress={()=>setReceipt(null)}/></>:null}
      </SheetModal>
      <SheetModal
        visible={adjustItem !== null}
        title={`Adjust stock · ${adjustItem?.SKU ?? ''}`}
        subtitle={adjustItem ? `${adjustItem.ProductName} (current: ${adjustItem.AvailableQuantity})` : undefined}
        onClose={() => setAdjustItem(null)}
      >
        <View style={workspaceStyles.row}>
          {['-5', '-1', '+1', '+5', '+10'].map((p) => (
            <Action key={p} compact secondary label={p} onPress={() => setDelta(p)} />
          ))}
        </View>
        <Alert>{error}</Alert>
        {!preview && adjustItem ? <Alert>{'Check quantity. Available now: '+adjustItem.AvailableQuantity}</Alert>:null}
        <Field label="Quantity delta (+ or -)" value={delta} onChangeText={setDelta} keyboardType="numbers-and-punctuation" />
        <Copy>{preview ? `Expected available stock: ${preview.after}` : 'Enter a non-zero whole number within ±100,000. Available stock cannot go below zero.'}</Copy>
        <Field label="Audit reason" value={reason} onChangeText={setReason} placeholder="e.g. Fresh studio batch" />
        <Action label={busy ? 'Saving…' : 'Apply adjustment'} disabled={busy || !preview} onPress={() => void applyAdjust()} />
      </SheetModal>
    </>
  );
}

export function SellerConfirmationsScreen() {
  const { request } = useAccount();
  const [filter, setFilter] = useState<'all' | 'open' | 'answered' | 'closed'>('all');
  const query = useWorkspaceQuery<{ ID: number; CaseNumber: string; Question: string; Messages?:{Author:string; Body:string}[]; Answer?: string; Status: string }[]>(
    '/seller/confirmations',
  );
  const [replyId, setReplyId] = useState<number | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  return (
    <>
      <ChipBar
        value={filter}
        onChange={setFilter}
        options={[
          { label: 'All', value: 'all' },
          { label: 'Open', value: 'open' },
          { label: 'Answered', value: 'answered' },
          { label: 'Closed', value: 'closed' },
        ]}
      />
      <Alert>{error}</Alert>
      <ReadResult query={query} empty="No company confirmation requests right now.">
        {(rows) => {
          const filtered = filter === 'all' ? rows : rows.filter((r) => r.Status === filter);
          if (!filtered.length) {
            return (
              <Card>
                <Copy>No confirmation requests match this filter.</Copy>
              </Card>
            );
          }
          return filtered.map((r) => (
            <Card key={r.ID}>
              <View style={workspaceStyles.between}>
                <Text style={workspaceStyles.emphasis}>{r.CaseNumber}</Text>
                <StatusBadge status={r.Status} />
              </View>
              <Copy>{r.Question}</Copy>
              {r.Messages?.map((m,i)=><DetailRow key={i} label={m.Author} value={m.Body}/>)}
              {r.Answer ? <DetailRow label="Your reply" value={r.Answer} /> : null}
              {r.Status === 'open' ? <Action label="Reply" compact onPress={() => setReplyId(r.ID)} /> : null}
            </Card>
          ));
        }}
      </ReadResult>
      <ConfirmActionModal
        visible={replyId !== null}
        title="Reply to confirmation request"
        message="Send your pickup/fulfillment confirmation to WeevCrafts support."
        confirmLabel="Send reply"
        requireReason
        reasonLabel="Message"
        minReasonLength={4}
        busy={busy}
        onCancel={() => setReplyId(null)}
        onConfirm={(msg) => {
          if (!replyId) return;
          setBusy(true);
          void request(`/seller/confirmations/${replyId}/reply`, {
            method: 'POST',
            body: { message: msg, request_key: makeIdempotencyKey('sconf') },
          })
            .then(() => {
              hapticSuccess();
              setReplyId(null);
              return query.refetch();
            })
            .catch((e: Error) => setError(e.message))
            .finally(() => setBusy(false));
        }}
      />
    </>
  );
}

export function SellerSupportScreen() {
  const { account, request } = useAccount();
  const query = useWorkspaceQuery<SupportTicket[]>('/seller/support');
  const [selectedId, setSelectedId] = useState<number | null>(null);
  const detailQuery = useWorkspaceQuery<{
    ticket: SupportTicket;
    messages: SupportMessage[];
    attachments?: SupportAttachment[];
  }>(`/seller/support/${selectedId}`, selectedId !== null);

  const [creating, setCreating] = useState(false);
  const [orderNumber, setOrderNumber] = useState('');
  const [subject, setSubject] = useState('');
  const [message, setMessage] = useState('');
  const [reply, setReply] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');

  const uploadAttachment = async (source: 'image' | 'pdf') => {
    if (selectedId === null) return;
    setError('');
    try {
      let uri = '';
      let name = '';
      let mime = '';
      if (source === 'image') {
        const res = await ImagePicker.launchImageLibraryAsync({ mediaTypes: ['images'], quality: 0.85 });
        if (res.canceled || !res.assets[0]) return;
        uri = res.assets[0].uri;
        name = res.assets[0].fileName || 'attachment.jpg';
        mime = res.assets[0].mimeType || 'image/jpeg';
      } else {
        const res = await DocumentPicker.getDocumentAsync({ type: 'application/pdf', copyToCacheDirectory: true });
        if (res.canceled || !res.assets[0]) return;
        uri = res.assets[0].uri;
        name = res.assets[0].name || 'attachment.pdf';
        mime = res.assets[0].mimeType || 'application/pdf';
      }
      setBusy(true);
      const form = new FormData();
      form.append('files', { uri, name, type: mime } as unknown as Blob);
      await request(`/seller/support/${selectedId}/attachments`, { method: 'POST', body: form });
      hapticSuccess();
      setNotice(`Uploaded ${name}.`);
      await detailQuery.refetch();
    } catch (e) {
      hapticError();
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const [attachment,setAttachment] = useState<{uri:string;name:string}|null>(null);
  const [files,setFiles]=useState(false);
  const openAttachment = async (att: SupportAttachment) => {
    const id = att.id ?? att.ID;
    const filename = att.file_name ?? att.FileName ?? 'attachment';
    if (!id) return;
    try {
      const dir = new Directory(Paths.cache, 'seller-support');
      if (!dir.exists) dir.create({ intermediates: true });
      const target = new File(dir, `att-${id}-${filename.replace(/[^a-zA-Z0-9._-]/g, '_')}`);
      const headers: Record<string, string> = {};
      if (account?.token) headers.Authorization = `Bearer ${account.token}`;
      await File.downloadFileAsync(`${catalogOrigin()}/api/v1/mobile/seller/support/attachments/${id}`, target, {
        headers,
        idempotent: true,
      });
      setAttachment({uri:target.uri,name:filename});
    } catch (e) {
      setError((e as Error).message);
    }
  };

  if (selectedId !== null) {
    return (
      <>
        <Action label="Back to seller cases" secondary onPress={() => setSelectedId(null)} />
        <Alert>{error}</Alert>
        <Alert tone="success">{notice}</Alert>
        <ReadResult query={detailQuery}>
          {({ ticket, messages, attachments }) => (
            <>
              <Card>
                <View style={workspaceStyles.between}>
                  <Subheading>{ticket.subject}</Subheading>
                  <StatusBadge status={ticket.status} />
                </View>
                {ticket.order_number ? <DetailRow label="Order" value={ticket.order_number} /> : null}
              </Card>
              <Action label={'Attachments ('+(attachments?.length ?? 0)+')'} secondary onPress={()=>setFiles(!files)}/>
              <SheetModal visible={!!attachment} title="File preview" onClose={()=>setAttachment(null)}>
                {attachment ? <>
                  {/\.(png|jpg|jpeg|webp)$/i.test(attachment.name)?<Image resizeMode="contain" style={{width:'100%',height:260}} source={{uri:attachment.uri}}/>:null}
                  <Copy>{attachment.name}</Copy>
                  <Action label="Open file" onPress={()=>void Sharing.shareAsync(attachment.uri).catch(()=>setError('Cannot open file.'))}/>
                </>:null}
              </SheetModal>
              {files ? <>
              <Card>
                <View style={workspaceStyles.between}>
                  <Subheading>Attachments ({attachments?.length ?? 0})</Subheading>
                  <View style={workspaceStyles.row}>
                    <Action compact secondary label="Photo" disabled={busy} onPress={() => void uploadAttachment('image')} />
                    <Action compact secondary label="PDF" disabled={busy} onPress={() => void uploadAttachment('pdf')} />
                  </View>
                </View>
                {attachments?.map((a, idx) => {
                  const id = a.id ?? a.ID ?? idx;
                  const name = a.file_name ?? a.FileName ?? `Attachment ${idx + 1}`;
                  return (
                    <View key={id} style={workspaceStyles.between}>
                      <Text style={[workspaceStyles.muted, { flex: 1 }]} numberOfLines={1}>
                        {name}
                      </Text>
                      <Action compact secondary label="Open" onPress={() => void openAttachment(a)} />
                    </View>
                  );
                })}
              </Card>
              </>:null}
              {(messages ?? []).map((m) => (
                <Card key={m.id}>
                  <View style={workspaceStyles.between}>
                    <Text style={workspaceStyles.emphasis}>{m.author}</Text>
                    <Text style={workspaceStyles.muted}>{statusLabel(m.author_role)}</Text>
                  </View>
                  <Copy>{m.body}</Copy>
                </Card>
              ))}
              <Card>
                <Field label="Reply" value={reply} onChangeText={setReply} multiline />
                <Action
                  label={busy ? 'Sending…' : 'Send reply'}
                  disabled={busy || !reply.trim()}
                  onPress={() => {
                    setBusy(true);
                    void request(`/seller/support/${selectedId}/reply`, {
                      method: 'POST',
                      body: { message: reply.trim() },
                    })
                      .then(() => {
                        setReply('');
                        return detailQuery.refetch();
                      })
                      .catch((e: Error) => setError(e.message))
                      .finally(() => setBusy(false));
                  }}
                />
              </Card>
            </>
          )}
        </ReadResult>
      </>
    );
  }

  return (
    <>
      <SectionHeader
        title="Seller support"
        right={<Action compact label="New case" onPress={() => setCreating(true)} />}
      />
      <Alert>{error}</Alert>
      <ReadResult query={query} empty="No seller support cases yet.">
        {(tickets) =>
          tickets.map((t) => (
            <Card key={t.id}>
              <View style={workspaceStyles.between}>
                <Text style={[workspaceStyles.emphasis, { flex: 1 }]}>{t.subject}</Text>
                <StatusBadge status={t.status} />
              </View>
              {t.order_number ? <DetailRow label="Order" value={t.order_number} /> : null}
              <Action label="Open" secondary compact onPress={() => setSelectedId(t.id)} />
            </Card>
          ))
        }
      </ReadResult>

      <SheetModal visible={creating} title="New case" onClose={() => setCreating(false)}>
        <Field label="Related order number (optional)" value={orderNumber} onChangeText={setOrderNumber} autoCapitalize="characters" />
        <Field label="Subject" value={subject} onChangeText={setSubject} />
        <Field label="Message (min 10 chars)" value={message} onChangeText={setMessage} multiline />
        <Action
          label="Submit case"
          disabled={subject.trim().length < 3 || message.trim().length < 10}
          onPress={() => {
            void request('/seller/support', {
              method: 'POST',
              body: {
                order_number: orderNumber.trim() || undefined,
                subject: subject.trim(),
                message: message.trim(),
              },
            })
              .then(() => {
                hapticSuccess();
                setCreating(false);
                setOrderNumber('');
                setSubject('');
                setMessage('');
                return query.refetch();
              })
              .catch((e: Error) => setError(e.message));
          }}
        />
      </SheetModal>
    </>
  );
}

type SellerClaimRow = {
  ID: number;
  Kind: string;
  Status: string;
  Resolution?: string;
  Reason?: string;
  AmountCents?: number;
  ReturnAWB?: string;
  ReturnCourier?: string;
  InspectionNote?: string;
};

export function SellerReturnsScreen() {
  const [returnId,setReturnId] = useState<number|null>(null);
  const [tab, setTab] = useState<'returns' | 'claims'>('returns');
  const query = useWorkspaceQuery<{
    returns: { ID: number; OrderNumber?: string; Status: string; Reason: string; Carrier?: string; Tracking?: string }[];
    claims?: SellerClaimRow[];
  }>('/seller/returns');

  return (
    <>
      <ChipBar
        value={tab}
        onChange={setTab}
        options={[
          { label: 'Returns', value: 'returns', count: query.data?.returns?.length ?? 0 },
          { label: 'Policy claims', value: 'claims', count: query.data?.claims?.length ?? 0 },
        ]}
      />
      <ReadResult query={query}>
        {({ returns, claims }) => {
          if (tab === 'claims') {
            return claims?.length ? (
              claims.map((c) => (
                <Card key={c.ID}>
                  <View style={workspaceStyles.between}>
                    <Text style={workspaceStyles.emphasis}>
                      Claim #{c.ID} · {statusLabel(c.Kind)}
                    </Text>
                    <StatusBadge status={c.Status} />
                  </View>
                  {c.Resolution ? <DetailRow label="Resolution" value={statusLabel(c.Resolution)} /> : null}
                  {c.AmountCents ? <DetailRow label="Amount" value={money(c.AmountCents)} /> : null}
                  {c.ReturnAWB ? <DetailRow label="Return AWB" value={`${c.ReturnCourier || 'Courier'} · ${c.ReturnAWB}`} /> : null}
                  {c.Reason ? <Copy>{c.Reason}</Copy> : null}
                </Card>
              ))
            ) : (
              <Card>
                <Copy>No policy claims on your items.</Copy>
              </Card>
            );
          }
          return returns?.length ? (
            returns.map((r) => (
              <Card key={r.ID}>
                <View style={workspaceStyles.between}>
                  <Text style={workspaceStyles.emphasis}>{r.OrderNumber || `Return #${r.ID}`}</Text>
                  <StatusBadge status={r.Status} />
                </View>
                <Action label="Return details" secondary compact onPress={()=>setReturnId(r.ID)}/>
                <SheetModal visible={returnId===r.ID} title={'Return #'+r.ID} onClose={()=>setReturnId(null)}>
                <DetailRow label="Status" value={statusLabel(r.Status)}/>
                {r.Tracking ? <DetailRow label="Tracking" value={`${r.Carrier || 'Courier'} · ${r.Tracking}`} /> : null}
                <Copy>{r.Reason}</Copy>
                </SheetModal>
              </Card>
            ))
          ) : (
            <Card>
              <Copy>No seller returns right now.</Copy>
            </Card>
          );
        }}
      </ReadResult>
    </>
  );
}

export function SellerEarningsScreen() {
  const [batch,setBatch] = useState<number|null>(null);
  const query = useWorkspaceQuery<{
    summary: SellerReportSummary;
    open_net_cents: number;
    settlements: {
      id: number;
      gross_cents: number;
      commission_cents: number;
      net_cents: number;
      status: string;
      bank_reference: string;
      created_at?: string;
    }[];
  }>('/seller/earnings');

  return (
    <ReadResult query={query}>
      {({ summary, open_net_cents, settlements }) => (
        <>
          <Amount label="Open payable" value={money(open_net_cents)} note="Pending settlement"/>
          <StatGrid
            items={[
              { label: 'Gross sales', value: money(summary.GrossSalesCents) },
              { label: 'Delivered orders', value: summary.DeliveredOrders },
              { label: 'Units sold', value: summary.UnitsSold },
            ]}
          />
          <StudioRow icon="bar-chart-2" label="Store analytics" note="Sales and top products" onPress={()=>openStudio('sellerAnalytics')}/>
          <Subheading>Settlement payouts ({settlements?.length ?? 0})</Subheading>
          {!settlements?.length ? (
            <Card>
              <Copy>No settlement batches created yet.</Copy>
            </Card>
          ) : (
            settlements.map((s) => (
              <Card key={s.id}>
                <View style={workspaceStyles.between}>
                  <Text style={workspaceStyles.emphasis}>
                    Batch #{s.id} · {money(s.net_cents)}
                  </Text>
                  <StatusBadge status={s.status} />
                </View>
                <Action secondary compact label="Settlement details" onPress={()=>setBatch(s.id)}/>
                <SheetModal visible={batch===s.id} title={'Settlement #'+s.id} onClose={()=>setBatch(null)}>
                <Amount label={'Batch #'+s.id+' · '+statusLabel(s.status)} value={money(s.net_cents)} note={s.created_at?.slice(0,10) || 'Net payout'}/>
                <DetailRow label="Gross" value={money(s.gross_cents)}/>
                <DetailRow label="Commission" value={money(s.commission_cents)}/>
                <DetailRow label="Net payout" value={money(s.net_cents)}/>
                {s.bank_reference ? <DetailRow label="Bank ref" value={s.bank_reference} /> : null}
                {s.created_at ? <DetailRow label="Created" value={s.created_at.slice(0, 10)} /> : null}
                </SheetModal>
              </Card>
            ))
          )}
        </>
      )}
    </ReadResult>
  );
}

export function SellerSetupScreen() {
  const [editing,setEditing] = useState(false);
  const { request } = useAccount();
  const query = useWorkspaceQuery<{
    id: number;
    display_name: string;
    status: string;
    public_location?: string;
    public_story?: string;
    public_technique?: string;
  }>('/seller/profile');
  const [name, setName] = useState<string | null>(null);
  const [location, setLocation] = useState<string | null>(null);
  const [technique, setTechnique] = useState<string | null>(null);
  const [story, setStory] = useState<string | null>(null);
  const [reason, setReason] = useState('');
  const [notice, setNotice] = useState('');
  const [error, setError] = useState('');

  const effName = name ?? query.data?.display_name ?? '';
  const effLoc = location ?? query.data?.public_location ?? '';
  const effTech = technique ?? query.data?.public_technique ?? '';
  const effStory = story ?? query.data?.public_story ?? '';

  return (
    <>
      <Alert>{error}</Alert>
      <Alert tone="success">{notice}</Alert>
      <ReadResult query={query}>
        {(p) => (
          <Card>
            <View style={workspaceStyles.between}>
              <Subheading>{p.display_name}</Subheading>
              <StatusBadge status={p.status} />
            </View>
            {!editing ? <>
              <DetailRow label="Location" value={p.public_location || 'Add location'}/>
              <DetailRow label="Technique" value={p.public_technique || 'Add technique'}/>
              <Copy>{p.public_story || 'Share the story behind your craft.'}</Copy>
              <Action label="Edit studio profile" onPress={()=>setEditing(true)}/>
            </> : <>
            <Field label="Studio display name" value={effName} onChangeText={setName} />
            <Field label="Craft region / town" value={effLoc} onChangeText={setLocation} placeholder="e.g. Bhuj, Gujarat" />
            <Field label="Traditional technique" value={effTech} onChangeText={setTechnique} placeholder="e.g. Extra-weft Kala cotton weaving" />
            <Field label="Artisan studio story" value={effStory} onChangeText={setStory} multiline />
            <Field label="Reason for update (min 4 chars)" value={reason} onChangeText={setReason} />
            <Action
              label="Save studio profile"
              disabled={reason.trim().length < 4 || !effName.trim()}
              onPress={() => {
                void request('/seller/profile', {
                  method: 'PATCH',
                  body: {
                    display_name: effName.trim(),
                    public_location: effLoc.trim(),
                    public_technique: effTech.trim(),
                    public_story: effStory.trim(),
                    reason: reason.trim(),
                  },
                })
                  .then(() => {
                    hapticSuccess();
                    setNotice('Studio profile updated.');
                    setEditing(false);
                    setReason('');
                    return query.refetch();
                  })
                  .catch((e: Error) => setError(e.message));
              }}
            />
            </>}
          </Card>
        )}
      </ReadResult>
    </>
  );
}
