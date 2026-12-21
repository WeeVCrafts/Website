import { StudioPage } from '@/features/workspace/studio';
import { useQueryClient } from '@tanstack/react-query';
import { router } from 'expo-router';
import { useState } from 'react';
import { OperationsOverview } from '@/features/workspace/operations';
import { SellerOverviewScreen } from '@/features/workspace/seller';
import { useAccount } from '@/features/workspace/session';
import { Action, Card, Copy, Loading, Subheading, WorkspacePage } from '@/features/workspace/ui';

export default function StaffWorkspaceHomeTab() {
  const { account, booting } = useAccount();
  const client = useQueryClient();
  const [refreshing, setRefreshing] = useState(false);

  const onRefresh = () => {
    setRefreshing(true);
    void client
      .invalidateQueries({ predicate: (q) => q.queryKey[0] === 'workspace' })
      .finally(() => setRefreshing(false));
  };

  if (booting) {
    return (
      <WorkspacePage>
        <Loading label="Checking account session" />
      </WorkspacePage>
    );
  }

  if (!account || account.role === 'customer') {
    return (
      <WorkspacePage>
        <Card accent>
          <Subheading>Staff workspace</Subheading>
          <Copy>Sign in with a Seller or Company account to access your workspace.</Copy>
          <Action label="Go to Account" onPress={() => router.replace('/account')} />
        </Card>
      </WorkspacePage>
    );
  }

  if (account.role === 'seller') return (
    <StudioPage section="sellerOverview" onRefresh={onRefresh} refreshing={refreshing}>
      <SellerOverviewScreen />
    </StudioPage>
  );

  return (
    <WorkspacePage onRefresh={onRefresh} refreshing={refreshing}>
      <OperationsOverview />
    </WorkspacePage>
  );
}
