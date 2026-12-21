// Included only in the locally assembled QA copy, never imported by the store app.
import React, { useState } from 'react';
import { AppState, Modal, Pressable, ScrollView, Text, View } from 'react-native';
import { File, Paths } from 'expo-file-system';
import * as Sharing from 'expo-sharing';

const build = 'WeevCrafts QA · live · BUILD_LABEL';
const now = () => new Date().toISOString();
const log = () => new File(Paths.document, 'qa-events.txt');
const nativeLog = () => new File(Paths.document, 'qa-native.txt');
const read = file => { try { return file.exists ? file.textSync() : ''; } catch { return ''; } };
let lines = [];
function record(kind) {
  try {
    lines.push(now()+' '+kind);
    lines = lines.slice(-120);
    const target = log(); if (!target.exists) target.create(); target.write(lines.join('\n'));
  } catch { /* Storage failure cannot block the app. */ }
}
function trace(error) {
  try {
    const name = ['TypeError','ReferenceError','SyntaxError','RangeError'].includes(error?.name) ? error.name : 'Error';
    const frames = (String(error?.stack || '').match(/:\d{1,7}:\d{1,9}(?=\)?\s*(?:\n|$))/g)||[]).slice(0,6);
    return name+' '+frames.join(' ');
  } catch { return 'Error'; }
}
if (!globalThis.__weevQa) {
  globalThis.__weevQa = true;
  try { lines = read(log()).split('\n').filter(Boolean); } catch {}
  record('launch '+build);
  const original = globalThis.fetch;
  globalThis.fetch = async function(input, init) {
    let group = 'other';
    try {
      const path = new URL(typeof input === 'string' ? input : input.url).pathname;
      const key = path.replace(/^\/api\/v1\/(mobile\/)?/,'').split('/')[0];
      // Record only a fixed section name, never resource IDs or query strings.
      const section = path.split('/ops/')[1]?.split('/')[0];
      if (key==='ops' && ['dashboard','audit','brands','categories','checkout-readiness','commissions','confirmations','coupons','customers','delivery-exceptions','finance','inventory','orders','payment-reviews','policy','products','returns','sellers','settings','settlements','support','users'].includes(section)) group = 'ops/'+section;
      else if (['auth','public','checkout','orders','cart','products','search','seller','customer','ops','notifications','push'].includes(key)) group = key;
    } catch {}
    const start = Date.now();
    try {
      const response = await original.call(globalThis,input,init);
      record(group+' HTTP '+response.status+' '+(Date.now()-start)+'ms');
      return response;
    } catch(error) {
      record(group+' '+(init?.signal?.aborted?'aborted':'network failure')+' '+(Date.now()-start)+'ms');
      throw error;
    }
  };
  const previous = globalThis.ErrorUtils?.getGlobalHandler?.();
  if (previous) globalThis.ErrorUtils.setGlobalHandler((e,fatal) => {
    record((fatal?'fatal ':'caught ')+trace(e));
    previous(e,fatal);
  });
  AppState.addEventListener('change',state=>record('app '+state));
}
export function Diagnostics() {
  const [report,setReport]=useState('');
  const [side,setSide]=useState(false);
  const display = () => setReport(build+'\n'+read(nativeLog()).slice(-2048)+'\n'+lines.slice().reverse().join('\n'));
  const share = async () => {
    try {
      const file = new File(Paths.cache,'WeevCrafts-QA.txt');
      if (!file.exists) file.create(); file.write(report);
      await Sharing.shareAsync(file.uri,{mimeType:'text/plain'});
    } catch { record('share failed'); display(); }
  };
  const button = (label,callback) => <Pressable accessibilityRole="button" onPress={callback} style={{padding:14,backgroundColor:'#123f32',borderRadius:12}}><Text style={{color:'white'}}>{label}</Text></Pressable>;
  return <>
    <View style={{position:'absolute',top:'45%',...(side?{left:0}:{right:0}),zIndex:1000}}>{button('QA',display)}</View>
    <Modal visible={!!report} onRequestClose={()=>setReport('')} animationType="slide">
      <View style={{flex:1,padding:18,paddingTop:50,paddingBottom:42,backgroundColor:'#fffdf8'}}>
        <Text style={{fontSize:20,color:'#123f32',fontWeight:'bold'}}>WeevCrafts diagnostics</Text>
        <Text style={{marginVertical:12}}>On this device only. Times in UTC. Review before sharing.</Text>
        <View style={{flexDirection:'row',gap:8,flexWrap:'wrap'}}>
          {button('Close',()=>setReport(''))}{button('Share',share)}
          {button('Move QA',()=>{setSide(!side);setReport('');})}
          {button('Clear',()=>{lines=[];try {for(const f of [log(),nativeLog()]) if(f.exists) f.delete();}catch{} display();})}
        </View>
        <ScrollView style={{marginTop:12}}><Text selectable style={{fontFamily:'monospace',fontSize:12}}>{report}</Text></ScrollView>
      </View>
    </Modal>
  </>;
}
