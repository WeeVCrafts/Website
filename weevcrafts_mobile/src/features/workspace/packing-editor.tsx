import { useState } from 'react';
import { Switch, View } from 'react-native';
import type { PackagingSetup, ProductOption } from '@/api/seller';
import { useAccount } from './session';
import { Action, Card, ChipBar, ConfirmActionModal, Copy, Field, Subheading, workspaceStyles } from './ui';

type Dimensions = { L: number; W: number; H: number };

export function PackingEditor({ setup, first, refresh }: {
  setup: PackagingSetup; first?: ProductOption; refresh: () => void;
}) {
  const { request } = useAccount();
  const [mode, setMode] = useState('closed');
  const [values, setValues] = useState<Record<string, string>>({});
  const [pickup, setPickup] = useState('');
  const [rotation, setRotation] = useState('fixed');
  const [fragile, setFragile] = useState(false);
  const [separate, setSeparate] = useState(false);
  const [message, setMessage] = useState('');
  const [busy, setBusy] = useState(false);
  const [confirm, setConfirm] = useState(false);
  const box = mode === 'box';
  const [variant, setVariant] = useState(0);
  const field = (key: string, label: string) => (
    <Field key={key} label={label} value={values[key] ?? ''} keyboardType={key === 'Name' ? 'default' : 'decimal-pad'}
      onChangeText={value => setValues(old => ({ ...old, [key]: value }))} />
  );
  function amount(key: string, scale = 1, optional = false) {
    const raw = values[key]?.trim();
    if (!raw && optional) return 0;
    if (!raw || !/^\d{1,7}(\.\d{1,2})?$/.test(raw)) throw new Error('Check ' + key);
    const units = Number(raw) * scale;
    if (Math.abs(units - Math.round(units)) > 0.000001) throw new Error('Check precision');
    return Math.round(units);
  }
  function dimensions(name: string): Dimensions {
    return { L: amount(name+'L',10), W: amount(name+'W',10), H: amount(name+'H',10) };
  }
  const save = async () => {
    if (busy) return;
    setBusy(true);
    try {
      const body = mode === 'packed' ? { Variant: variant, Packed: {
        WeightGrams: amount('WeightGrams'), LengthCM: amount('LengthCM'), WidthCM: amount('WidthCM'), HeightCM: amount('HeightCM'),
      }} : box ? { Carton: {
        Name: values.Name?.trim(), Pickup: pickup, Inside: dimensions('Inside'), Outside: dimensions('Outside'),
        Tare: amount('Tare'), Filler: amount('Filler'), MaxGross: amount('MaxGross'),
        Available: values.Stock?.trim() ? amount('Stock') : null, MaterialCents: amount('Cost',100,true),
      }} : { Item: {
        Variant: first?.ID, Pickup: pickup, Product: dimensions('Product'), Wrapped: dimensions('Wrapped'),
        Weight: amount('Weight'), WrappedWeight: amount('WrappedWeight'), TopLoad: fragile ? 0 : amount('TopLoad',1,true),
        Fragile: fragile, Separate: separate, FullRotation: rotation === 'any', TurnUpright: rotation === 'upright',
        PreparationDays: amount('Days',1,true),
      }};
      await request('/seller/packaging', {method:'POST',body:{...body, Verified:true}});
      setMode('closed');
      setValues({});
      setMessage('Measurements saved. Check fit before dispatch.');
      refresh();
    } catch {
      setMessage('Check dimensions, whole grams, pickup and stock. Refresh before retrying if the connection failed.');
    } finally {
      setBusy(false);
      setConfirm(false);
    }
  };
  const archiveCarton = async (cartonId: number) => {
    if (busy) return;
    setBusy(true);
    try {
      await request('/seller/packaging', { method: 'POST', body: { archive_carton_id: cartonId } });
      setMessage('Carton archived.');
      refresh();
    } catch {
      setMessage('Could not archive this carton right now.');
    } finally {
      setBusy(false);
    }
  };
  return <Card>
    <Subheading>Packing readiness</Subheading>
    <Copy>{setup.WrappedVariants} of {setup.TotalVariants} wrapped · {setup.MissingVariants} missing parcel measurements</Copy>
    {setup.Drafts?.length ? <Copy>Missing parcels · These are estimates. Check each sealed package before saving.</Copy> : null}
    {setup.Drafts?.map(d => <Action secondary key={d.Variant} label={d.Product+' · '+d.SKU} onPress={() => {
      setVariant(d.Variant); setMode('packed'); setMessage('');
      setValues(Object.fromEntries(Object.entries(d.Parcel).map(([k,v]) => [k,String(v)])));
    }}/>)}
    {mode === 'packed' ? <View>
      <Copy>{setup.Drafts?.find(d => d.Variant === variant)?.Product} · Check and correct the estimates</Copy>
      {field('WeightGrams','Packed weight (g)')}{field('LengthCM','Length (cm)')}{field('WidthCM','Width (cm)')}{field('HeightCM','Height (cm)')}
      <Action label="Save measured parcel" disabled={busy} onPress={() => setConfirm(true)} />
    </View> : null}
    {setup.BoxStarters?.length ? <Copy>Example boxes · Check inside and outside sizes, tare and capacity before saving.</Copy> : null}
    {setup.BoxStarters?.map(b => <Action secondary key={b.Name} label={b.Name+' · '+b.L+' × '+b.W+' × '+b.H+' cm'} onPress={() => {
      setMode('box'); setMessage(''); setValues({ Name:b.Name, InsideL:String(b.L-1),InsideW:String(b.W-1),InsideH:String(b.H-1),
        OutsideL:String(b.L),OutsideW:String(b.W),OutsideH:String(b.H), Tare:String(b.Tare),Filler:String(b.Filler),MaxGross:String(b.MaxGross) });
    }}/>)}
    {setup.Cartons?.map(c => <View key={c.ID} style={workspaceStyles.between}>
      <Copy>{c.Name} · {c.Pickup} · {c.Available ?? 'Stock untracked'}</Copy>
      <Action compact secondary disabled={busy} label="Archive" onPress={() => void archiveCarton(c.ID)} />
    </View>)}
    <ChipBar value={mode} onChange={next => { setMode(next); setValues({}); setMessage(''); }} options={[
      {label:'Overview',value:'closed'},{label:'Box',value:'box'},{label:'Item 1',value:'item'},
    ]} />
    {mode === 'closed' || mode === 'packed' ? null : !box && !first ? <Copy>Select item 1 above to measure a variant.</Copy> : <>
      <Copy>{box ? 'Use the same name and pickup to replace a box for future orders.' : first?.Product + ' · ' + first?.SKU}</Copy>
      <ChipBar value={pickup} onChange={setPickup} options={[{label:'Primary pickup',value:''}, ...(setup.PackingPickups ?? []).map(p => ({label:p,value:p}))]} />
      {box ? field('Name','Box name') : null}
      {(box ? ['Inside','Outside'] : ['Product','Wrapped']).map(name => <View key={name}>
        <Subheading>{name} dimensions</Subheading>
        {field(name+'L','Length (cm)')}{field(name+'W','Width (cm)')}{field(name+'H','Height (cm)')}
      </View>)}
      {box ? <>
        {field('Tare','Empty box (g)')}{field('Filler','Filler and tape (g)')}{field('MaxGross','Maximum loaded weight (g)')}
        {field('Stock','Stock (optional)')}{field('Cost','Cost per box (₹, optional)')}
      </> : <>
        {field('Weight','Product weight (g)')}{field('WrappedWeight','Wrapped weight (g)')}
        {field('Days','Preparation days (0–14, optional)')}
        <ChipBar value={rotation} onChange={setRotation} options={[{label:'Fixed',value:'fixed'},{label:'Upright',value:'upright'},{label:'Any rotation',value:'any'}]} />
        <View style={workspaceStyles.between}><Copy>Fragile</Copy><Switch accessibilityLabel="Fragile" value={fragile} onValueChange={setFragile}/></View>
        <View style={workspaceStyles.between}><Copy>Ship separately</Copy><Switch accessibilityLabel="Ship separately" value={separate} onValueChange={setSeparate}/></View>
        {!fragile ? field('TopLoad','Safe weight on top (g, default 0)') : null}
      </>}
      <Action label="Review measurements" disabled={busy} onPress={() => setConfirm(true)}/>
    </>}
      <ConfirmActionModal visible={confirm} title="Confirm measurements" message="I measured this box or product and verified the pickup location. These details affect future delivery prices."
        confirmLabel="Save" busy={busy} onCancel={() => setConfirm(false)} onConfirm={() => void save()}/>
    {message ? <Copy>{message}</Copy> : null}
  </Card>;
}
