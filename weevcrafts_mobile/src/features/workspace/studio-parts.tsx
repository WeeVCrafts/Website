import Feather from '@expo/vector-icons/Feather';
import { useState, type ReactNode } from 'react';
import { Image, Pressable, Text, View } from 'react-native';
import { productImageURL } from '@/api/catalog';
import { colors, fonts } from '@/ui/theme';
import { Action, Card, Copy, Subheading, workspaceStyles } from './ui';

export function ProductThumb({path}:{path?:string}) {
  const uri=path && productImageURL(path, 320);
  const [failed,setFailed]=useState('');
  return uri && uri!==failed ? <Image source={{uri}} style={{width:50,height:50,borderRadius:12}} onError={()=>setFailed(uri)}/> :
    <View style={{backgroundColor:colors.surfaceSoft,width:48,height:48,borderRadius:12,alignItems:'center',justifyContent:'center'}}>
      <Feather name="box" size={19} color={colors.forest}/>
    </View>;
}

export function Trend({points,small=false}:{points?:number[];small?:boolean}){
  const [width,setWidth]=useState(0);
  if(!points || points.length<2 || !points.every(Number.isFinite)) return null;
  const height=small?36:100;
  const high=Math.max(1,...points);
  const dx=width/(points.length-1);
  return <View accessible accessibilityLabel={`Sales trend, ${points.length} intervals`}
    style={{height,width:small?92:'100%'}} onLayout={e=>setWidth(e.nativeEvent.layout.width)}>
    {width>0 && points.slice(1).map((v,i)=>{
      const dy=(points[i]-v)*(height-6)/high;
      const length=Math.hypot(dx,dy);
      return <View key={i} style={{position:'absolute',left:i*dx+(dx-length)/2,
        top:height-4-points[i]*(height-6)/high+dy/2,width:length,height:3,borderRadius:2,
        backgroundColor:small?'#F4CE93':colors.forest,transform:[{rotate:`${Math.atan2(dy,dx)}rad`}]}}/>;
    })}
  </View>;
}

export function Amount({label,value,note}:{label:string;value:string;note:string}){
  return <View style={{gap:6,padding:20,borderRadius:18,backgroundColor:colors.forest}}>
    <Text style={{color:colors.surface,fontFamily:fonts.body}}>{label}</Text>
    <Text style={{color:colors.surface,fontFamily:fonts.strong,fontSize:30}}>{value}</Text>
    <Text style={{color:'#F4CE93',fontFamily:fonts.body}}>{note}</Text>
  </View>;
}

export function StudioState({icon,title,body,action,onPress}:{icon:keyof typeof Feather.glyphMap;title:string;body:string;action?:string;onPress?:()=>void}){
  return <Card><Feather name={icon} size={28} color={colors.forest}/>
    <Subheading>{title}</Subheading><Copy>{body}</Copy>
    {action && onPress ? <Action label={action} onPress={onPress}/> : null}
  </Card>;
}

export function LinkAction({label,onPress}:{label:string;onPress:()=>void}){
  return <Pressable accessibilityRole="button" onPress={onPress} style={{minHeight:44,justifyContent:'center'}}>
    <Text style={{color:colors.clay,fontFamily:fonts.strong,fontSize:13}}>{label}</Text>
  </Pressable>;
}

export function CartonDiagram({dimensions}:{dimensions:{L:number;W:number;H:number}}){
  return <View accessible accessibilityLabel="Outside carton measurements" style={{backgroundColor:'#F7EFE2',borderRadius:14,alignItems:'center',padding:14,gap:10}}>
    <View style={{flexDirection:'row',marginTop:14,marginBottom:6,alignItems:'center'}}>
      <View style={{width:108,height:67,backgroundColor:'#DBA666',borderWidth:1,borderColor:'#85582F',transform:[{skewY:'10deg'}]}}>
        <View style={{width:16,height:66,backgroundColor:'#F7CF94',alignSelf:'center'}}/>
      </View>
      <View style={{width:44,height:67,backgroundColor:'#B87C45',borderWidth:1,borderColor:'#85582F',transform:[{skewY:'-23deg'}]}}/>
      <View style={{position:'absolute',width:108,height:19,top:-18,left:22,backgroundColor:'#ECC38A',borderWidth:1,borderColor:'#85582F',transform:[{skewY:'10deg'},{skewX:'-66deg'}]}}/>
    </View>
    <Text style={workspaceStyles.emphasis}>{dimensions.L/10} × {dimensions.W/10} × {dimensions.H/10} cm</Text>
  </View>;
}

export function UploadReview({asset,video,failed,busy,choose,confirm,children}:{
  asset:{uri:string;fileName?:string|null};video?:boolean;failed:boolean;busy:boolean;choose:()=>void;confirm:()=>void;children?:ReactNode;
}){
  return <>
    {video ? <Feather name="video" color={colors.forest} size={42}/> :
      <Image source={{uri:asset.uri}} style={{height:190,borderRadius:14,width:'100%'}} resizeMode="contain"/>}
    <Text style={workspaceStyles.emphasis}>{asset.fileName || (video?'Packing video':'Product photo')}</Text>
    {children}
    {failed ? <Copy>Upload interrupted. Check the connection and try again.</Copy> : null}
    <Action secondary label="Choose another file" disabled={busy} onPress={choose}/>
    <Action label={busy?'Uploading…':failed?'Retry upload':video?'Upload video':'Upload photo'} disabled={busy} onPress={confirm}/>
  </>;
}
