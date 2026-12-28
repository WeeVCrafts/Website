import { useQuery } from '@tanstack/react-query';
import { Stack } from 'expo-router';
import { Linking } from 'react-native';
import { getPublicPolicies } from '@/api/catalog';
import { Action, Card, Copy, Heading, Loading, Subheading, WorkspacePage } from '@/features/workspace/ui';
import { useAccount } from '@/features/workspace/session';
import { translate, type SupportedLanguage } from '@/i18n';

export default function PoliciesScreen() {
  const { preferredLanguage } = useAccount();
  const language: SupportedLanguage = preferredLanguage;
  const query = useQuery({
    queryKey: ['public-policies', language],
    queryFn: ({ signal }) => getPublicPolicies(signal, language),
  });

  return (
    <>
      <Stack.Screen options={{ title: translate('buyerProtection', language) }} />
      <WorkspacePage onRefresh={() => void query.refetch()} refreshing={query.isRefetching}>
        <Heading>{translate('buyerProtection', language)}</Heading>
        {query.isPending ? (
          <Loading label={translate('loadingPolicies', language)} />
        ) : query.data ? (
          <>
            <Card accent>
              <Subheading>{translate('customerCare', language)}</Subheading>
              <Copy>{query.data.shipping_information || translate('handcraftedShippingFallback', language)}</Copy>
              {query.data.support_email ? (
                <Action
                  secondary
                  label={`${translate('email', language)} ${query.data.support_email}`}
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
                <Subheading>{translate('faq', language)}</Subheading>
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
              {translate('policyFallback', language)}
            </Copy>
          </Card>
        )}
      </WorkspacePage>
    </>
  );
}
