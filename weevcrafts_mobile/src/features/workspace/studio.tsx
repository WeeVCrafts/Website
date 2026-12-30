import { ProductThumb } from './studio-parts';
import Feather from '@expo/vector-icons/Feather';
import { router, useIsFocused, useLocalSearchParams } from 'expo-router';
import type { ComponentProps } from 'react';
import { Image, Pressable, StyleSheet, Text, View } from 'react-native';
import { SafeAreaView } from 'react-native-safe-area-context';
import { colors, fonts } from '@/ui/theme';
import { sectionTitle, type Section } from './roles';
import { useAccount } from './session';
import { AccountAvatar, Action, Alert, Card, StudioContext, Subheading, WorkspacePage } from './ui';

type Icon = keyof typeof Feather.glyphMap;
type Destination = Section | 'more';
const tabs: [Destination,string,Icon][] = [
  ['sellerOverview','Studio','home'], ['fulfillment','Orders','package'],
  ['sellerCatalog','Products','grid'], ['sellerEarnings','Earnings','bar-chart-2'], ['more','More','menu'],
];
const groups: [string, [Section, string, Icon][]][] = [
  ['Orders & support', [['packaging','Box fit','box'],['sellerConfirmations','Confirmations','check-circle'],
    ['sellerReturns','Returns & claims','rotate-ccw'],['sellerSupport','Support cases','headphones']]],
  ['Studio', [['sellerInventory','Stock levels','layers'],['sellerInternational','US export catalogue','globe'],['sellerAnalytics','Store analytics','pie-chart'],
    ['sellerSetup','Studio profile','sliders']]],
  ['Account & security', [['profile','My profile & password','user'],['notifications','Notifications','bell'],
    ['sessions','Devices & sessions','smartphone'],['privacy','Privacy centre','lock']]],
];

export function openStudio(section: Section, params: Record<string,string> = {}) {
  router.push({pathname:'/workspace/[section]',params:{section,...params}});
}

export function StudioRow({image,icon,label,note,badge,warning,onPress}: {
  image?:string; icon:Icon; label:string; note?:string; badge?:string; warning?:boolean; onPress:()=>void;
}) {
  return <Pressable accessibilityRole="button" accessibilityLabel={[label,note,badge].filter(Boolean).join(", ")} onPress={onPress} style={({pressed})=>[styles.row,pressed && styles.pressed]}>
    {image ? <ProductThumb path={image}/> : <View style={styles.icon}><Feather name={icon} size={17} color={colors.forest}/></View>}
    <View style={{flex:1,gap:3}}>
      <Text style={styles.label}>{label}</Text>
      {note ? <Text style={styles.note}>{note}</Text> : null}
    </View>
    {badge ? <Text style={[styles.badge,warning && styles.warning]}>{badge}</Text> :
      <Feather name="chevron-right" size={17} color={colors.muted}/>}
  </Pressable>;
}

export function StudioTools() {
  const {signOut,sessionNotice} = useAccount();
  return <>
    <Alert tone="info">{sessionNotice}</Alert>
    {groups.map(([heading,items])=><View key={heading} style={{gap:9}}>
      <Subheading>{heading}</Subheading>
      <Card>{items.map(([section,label,icon])=>
        <StudioRow key={section} label={label} icon={icon} onPress={()=>openStudio(section)}/>)}</Card>
    </View>)}
    <Action secondary label="Browse marketplace" onPress={()=>router.navigate('/')}/>
    <Action secondary label="Sign out" onPress={()=>void signOut()}/>
  </>;
}

const titles:Partial<Record<Destination,string>> = {
  profile:'Account & security', privacy:'Privacy centre', sessions:'Devices & sessions',
  more:'Studio tools', fulfillment:'Fulfillment', packaging:'Box fit', sellerInventory:'Stock levels',
  sellerEarnings:'Earnings & reports', sellerSupport:'Support cases', sellerAnalytics:'Store analytics',
  sellerSetup:'Studio profile', sellerInternational:'US export catalogue', sellerReturns:'Returns & claims', sellerConfirmations:'Confirmations',
};
export function StudioPage({section,children,...refresh}:ComponentProps<typeof WorkspacePage> & {section:Destination}) {
  const {account, avatarVersion} = useAccount();
  const focused = useIsFocused();
  const {stage,orderNumber}=useLocalSearchParams<{stage?:string;orderNumber?:string}>();
  const group = section==='fulfillment'?'Orders':section==='packaging'?'Packaging':
    section==='sellerCatalog'?'Products':section==='sellerInventory'?'Inventory':
    section==='sellerAnalytics'||section==='sellerEarnings'?'Earnings':
    section==='sellerSupport'?'Support':section==='sellerReturns'?'Returns':
    section==='sellerConfirmations'?'Confirmations':section.startsWith('seller')||section==='more'?'Seller studio':'Account';
  const active = section==='sellerInventory' ? 'sellerCatalog' : section==='sellerAnalytics' ? 'sellerEarnings'
    : tabs.some(([id])=>id===section) ? section : 'more';
  const switchTab = (id:Destination)=>{
    if(id==='more') {
      if(router.canDismiss()) router.dismissTo('/account'); else router.navigate('/account');
    } else if(id==='sellerOverview') {
      if(router.canDismiss()) router.dismissTo('/workspace-home'); else router.navigate('/workspace-home');
    }
    else if(section==='more' || section==='sellerOverview') openStudio(id);
    else router.replace({pathname:'/workspace/[section]',params:{section:id}});
  };
  return <StudioContext.Provider value>
    <SafeAreaView aria-hidden={!focused} style={styles.page}>
      <WorkspacePage {...refresh}>
        <View style={styles.header}>
          {section!=='sellerOverview' && section!=='more' ?
            <Pressable accessibilityLabel="Go back" accessibilityRole="button" style={styles.back}
              onPress={()=>router.canGoBack()?router.back():router.replace('/workspace-home')}>
              <Feather name="arrow-left" size={20} color={colors.forest}/>
            </Pressable> : <Image source={require('../../../assets/mark.png')} style={{width:32,height:32}}/>}
          <Text style={styles.brand}>WeevCrafts</Text>
          <Pressable accessibilityRole="button" accessibilityLabel="Notifications" style={styles.button} onPress={()=>openStudio('notifications')}>
            <Feather name="bell" size={17} color={colors.forest}/>
            {account?.unreadCount ? <View style={styles.dot}/> : null}
          </Pressable>
          <Pressable accessibilityRole="button" accessibilityLabel="Profile" style={styles.button} onPress={()=>openStudio('profile')}>
            {account?.hasAvatar ? (
              <AccountAvatar role="seller" hasAvatar displayName={account.displayName} avatarVersion={avatarVersion} token={account.token} size={28}/>
            ) : (
              <Feather name="user" size={17} color={colors.forest}/>
            )}
          </Pressable>
        </View>
        <View style={{gap:4}}>
          <Text style={styles.kicker}>{group.toUpperCase()}</Text>
          {section!=='sellerOverview' && section!=='sellerCatalog' ?
            <Text accessibilityRole="header" style={studioTitle}>{section==='fulfillment' && orderNumber?'Order '+orderNumber:section==='fulfillment' && stage==='recent'?'Recent orders':titles[section] ?? (section==='more'?'Studio tools':sectionTitle(section))}</Text> : null}
        </View>
        {children}
      </WorkspacePage>
      <View style={styles.tabs}>
        {tabs.map(([id,label,icon])=>{
          const color=active===id?colors.clay:colors.forest;
          return <Pressable key={id} accessibilityRole="tab" accessibilityLabel={label} accessibilityState={{selected:active===id}}
            style={styles.tab} onPress={()=>switchTab(id)}>
            <Feather name={icon} color={color} size={16}/>
            <Text style={{fontFamily:fonts.strong,fontSize:11,color,textAlign:'center'}}>{label}</Text>
          </Pressable>;
        })}
      </View>
    </SafeAreaView>
  </StudioContext.Provider>;
}

export const studioTitle={fontFamily:fonts.title,fontSize:30,lineHeight:39,color:colors.forest};
const styles=StyleSheet.create({
  page:{flex:1,backgroundColor:colors.paper},
  tabs:{flexDirection:'row',borderTopWidth:1,borderColor:colors.border,backgroundColor:colors.surface},
  tab:{flex:1,alignItems:'center',justifyContent:'center',gap:5,minHeight:58,paddingVertical:7},
  header:{flexDirection:'row',alignItems:'center',marginBottom:6},
  button:{width:44,height:44,alignItems:'center',justifyContent:'center'},
  back:{width:44,height:44,justifyContent:'center'},
  dot:{position:'absolute',top:9,right:10,width:7,height:7,borderRadius:4,backgroundColor:colors.clay},
  kicker:{fontFamily:fonts.strong,color:colors.clay,fontSize:11,letterSpacing:1.6},
  brand:{flex:1,fontFamily:fonts.title,fontSize:22,color:colors.forest,marginLeft:8},
  row:{minHeight:52,flexDirection:'row',alignItems:'center',gap:10},
  icon:{width:40,height:40,backgroundColor:colors.surfaceSoft,borderRadius:12,alignItems:'center',justifyContent:'center'},
  pressed:{opacity:0.65},
  label:{fontFamily:fonts.strong,color:colors.ink,fontSize:15},
  note:{fontFamily:fonts.body,color:colors.muted,fontSize:13},
  badge:{maxWidth:'40%',fontFamily:fonts.strong,fontSize:12,padding:7,color:colors.forest,backgroundColor:'#E4F2EC',borderRadius:8},
  warning:{color:colors.clay,backgroundColor:'#FCECE8'},
});
