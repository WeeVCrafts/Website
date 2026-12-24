import { SignInView } from '@/features/workspace/auth';
import { CustomerOrders } from '@/features/workspace/customer';
import { useAccount } from '@/features/workspace/session';
import { Loading, WorkspacePage } from '@/features/workspace/ui';

export default function OrdersTab() {
  const { account, booting } = useAccount();
  if (booting) return <WorkspacePage><Loading label="Checking account session" /></WorkspacePage>;
  if (account) {
    return (
      <WorkspacePage>
        <CustomerOrders />
      </WorkspacePage>
    );
  }
  return (
    <WorkspacePage>
      <SignInView />
    </WorkspacePage>
  );
}
