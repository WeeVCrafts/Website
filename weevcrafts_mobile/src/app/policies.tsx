import { useQuery } from '@tanstack/react-query';
import { Stack } from 'expo-router';
import { Linking } from 'react-native';
import { getPublicPolicies } from '@/api/catalog';
import { Action, Card, Copy, Heading, Loading, Subheading, WorkspacePage } from '@/features/workspace/ui';

export default function PoliciesScreen() {
  const query = useQuery({
    queryKey: ['public-policies'],
    queryFn: ({ signal }) => getPublicPolicies(signal),
  });

  return (
    <>
      <Stack.Screen options={{ title: 'Policies & Support' }} />
      <WorkspacePage onRefresh={() => void query.refetch()} refreshing={query.isRefetching}>
        <Heading>Policies & Buyer Protection</Heading>
        {query.isPending ? (
          <Loading label="Loading marketplace policies" />
        ) : query.data ? (
          <>
            <Card accent>
              <Subheading>Customer Care</Subheading>
              <Copy>{query.data.shipping_information || 'Handcrafted items ship direct from artisan studios across India.'}</Copy>
              {query.data.support_email ? (
                <Action
                  secondary
                  label={`Email ${query.data.support_email}`}
                  onPress={() => void Linking.openURL(`mailto:${query.data?.support_email}`)}
                />
              ) : null}
            </Card>

            {query.data.sections.map((s) => (
              <Card key={s.slug}>
                <Subheading>{s.title}</Subheading>
                <Copy>{s.summary}</Copy>
              </Card>
            ))}

            {query.data.faq.length ? (
              <Card>
                <Subheading>Frequently Asked Questions</Subheading>
                {query.data.faq.map((item, idx) => (
                  <Copy key={idx}>
                    {`\n${item.q}\n${item.a}`}
                  </Copy>
                ))}
              </Card>
            ) : null}
          </>
        ) : (
          <Card>
            <Copy>
              Every WeevCrafts order includes buyer protection, verified artisan fulfillment, and 7-day return eligibility on returnable crafts.
            </Copy>
          </Card>
        )}
      </WorkspacePage>
    </>
  );
}
