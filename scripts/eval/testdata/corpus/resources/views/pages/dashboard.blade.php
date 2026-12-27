@extends('layouts.app')

@section('content')
  <x-notice-banner type="warning" title="{{ $dashboardTitle }}">
    {{ format_dashboard_summary($summary) }}
  </x-notice-banner>
  @php
    function format_dashboard_summary(array $summary): string
    {
        return implode(', ', $summary);
    }
    $dashboardTitle = 'Operations Dashboard';
  @endphp
  @include('partials.dashboard-footer')
@endsection
