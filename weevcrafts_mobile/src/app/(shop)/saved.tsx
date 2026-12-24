import { SignInView } from '@/features/workspace/auth';
import { WishlistScreen } from '@/features/workspace/customer-extras';
import { useAccount } from '@/features/workspace/session';
import { Copy, Loading, Subheading, WorkspacePage } from '@/features/workspace/ui';
import { View } from 'react-native';

export default function SavedTab() {
  const { account, booting } = useAccount();
  if (booting) return <WorkspacePage><Loading label="Checking account session" /></WorkspacePage>;
  if (account) {
    return (
      <WorkspacePage>
        <View style={{ gap: 3 }}>
          <Subheading>Saved for later</Subheading>
          <Copy>Keep the pieces that feel like you close at hand.</Copy>
        </View>
        <WishlistScreen />
      </WorkspacePage>
    );
  }
  return (
    <WorkspacePage>
      <SignInView />
    </WorkspacePage>
  );
}
