import { useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { ShoppingBag } from '@/features/workspace/customer';
import { WorkspacePage } from '@/features/workspace/ui';

export default function BagTabScreen() {
  const client = useQueryClient();
  const [refreshing, setRefreshing] = useState(false);

  const onRefresh = () => {
    setRefreshing(true);
    void client
      .invalidateQueries({ predicate: (q) => q.queryKey[0] === 'cart' || q.queryKey[0] === 'bootstrap' })
      .finally(() => setRefreshing(false));
  };

  return (
    <WorkspacePage onRefresh={onRefresh} refreshing={refreshing}>
      <ShoppingBag />
    </WorkspacePage>
  );
}
