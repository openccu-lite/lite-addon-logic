<script lang="ts">
    // The map of the settings' location: a click sets the point, the marker can be dragged, and
    // the marker follows the fields. It exists only while the user has it open: the map library
    // (Leaflet, bundled with the page) is loaded then, and the browser fetches the tiles from
    // OpenStreetMap's tile server then - never before. With no point the view shows Germany,
    // Austria and Switzerland.
    import {onMount} from 'svelte';
    import {t} from 'occulite-ui/i18n';
    import type {Map as LeafletMap, Marker} from 'leaflet';

    import {DACH, POINT_ZOOM, TILE_ATTRIBUTION, TILE_HOST, TILE_MAX_ZOOM, TILE_URL, formatCoordinate, samePoint, type Point} from './location.js';

    let {point, onpick}: {point: Point | null; onpick: (latitude: number, longitude: number) => void} = $props();

    let el: HTMLDivElement;
    let L: typeof import('leaflet') | null = null;
    let map: LeafletMap | null = null;
    let marker: Marker | null = null;
    let ready = $state(false);
    let failed = $state('');
    let tilesMissing = $state(false);
    // what the page's tests read: where the marker is and what the view shows
    let markerAt = $state('');
    let view = $state('');

    const PIN = '<svg viewBox="0 0 24 32" width="24" height="32" aria-hidden="true"><path d="M12 1C6 1 1.5 5.6 1.5 11.4 1.5 19 12 31 12 31s10.5-12 10.5-19.6C22.5 5.6 18 1 12 1z"/><circle cx="12" cy="11.5" r="4"/></svg>';

    function place(p: Point | null) {
        if (!L || !map) return;
        if (!p) {
            marker?.remove();
            marker = null;
            markerAt = '';
            return;
        }
        if (!marker) {
            marker = L.marker([p.latitude, p.longitude], {
                draggable: true,
                autoPan: true,
                alt: t('The location'),
                icon: L.divIcon({className: 'lgc-map-pin', html: PIN, iconSize: [24, 32], iconAnchor: [12, 31]}),
            }).addTo(map);
            const dragged = () => {
                const at = marker!.getLatLng();
                markerAt = `${formatCoordinate(at.lat)},${formatCoordinate(at.lng)}`;
                onpick(at.lat, at.lng);
            };
            marker.on('drag', dragged);
            marker.on('dragend', dragged);
        } else {
            marker.setLatLng([p.latitude, p.longitude]);
        }
        markerAt = `${formatCoordinate(p.latitude)},${formatCoordinate(p.longitude)}`;
    }

    /** Back to the view without a location (the location was removed). */
    export function home() {
        map?.fitBounds(DACH);
    }

    onMount(() => {
        let gone = false;
        (async () => {
            try {
                const [leaflet] = await Promise.all([import('leaflet'), import('leaflet/dist/leaflet.css')]);
                if (gone) return;
                L = leaflet;
                // the wheel scrolls the page until the map was clicked: a map in the middle of a
                // page must not catch the scrolling
                map = leaflet.map(el, {scrollWheelZoom: false, worldCopyJump: true});
                map.attributionControl.setPrefix('<a href="https://leafletjs.com" target="_blank" rel="noopener">Leaflet</a>');
                const tiles = leaflet.tileLayer(TILE_URL, {
                    maxZoom: TILE_MAX_ZOOM,
                    attribution: TILE_ATTRIBUTION,
                    // the tile server asks for a referrer; it gets the page's origin and never its path
                    referrerPolicy: 'strict-origin-when-cross-origin',
                });
                tiles.on('tileerror', () => (tilesMissing = true));
                tiles.on('tileload', () => (tilesMissing = false));
                tiles.addTo(map);
                if (point) map.setView([point.latitude, point.longitude], POINT_ZOOM);
                else map.fitBounds(DACH);
                const seen = () => {
                    const c = map!.getCenter();
                    view = `${map!.getZoom()}/${c.lat.toFixed(3)}/${c.lng.toFixed(3)}`;
                };
                map.on('moveend zoomend', seen);
                seen();
                map.on('click', (e) => {
                    place({latitude: e.latlng.lat, longitude: e.latlng.lng});
                    onpick(e.latlng.lat, e.latlng.lng);
                });
                el.addEventListener('focus', () => map?.scrollWheelZoom.enable());
                el.addEventListener('blur', () => map?.scrollWheelZoom.disable());
                place(point);
                ready = true;
            } catch (e) {
                failed = e instanceof Error ? e.message : String(e);
            }
        })();
        return () => {
            gone = true;
            map?.remove();
            map = null;
            marker = null;
        };
    });

    // the fields changed (typed, the browser's location, removed): the marker follows, and the
    // view goes there when the point is out of sight or the map still shows half a continent
    $effect(() => {
        const p = point;
        if (!ready || !map) return;
        const at = marker?.getLatLng();
        const shown = at ? {latitude: at.lat, longitude: at.lng} : null;
        if (samePoint(p, shown)) return;
        place(p);
        if (p && (map.getZoom() < 9 || !map.getBounds().contains([p.latitude, p.longitude]))) {
            map.setView([p.latitude, p.longitude], Math.max(map.getZoom(), POINT_ZOOM));
        }
    });
</script>

<div class="lgc-map-frame" data-testid="location-map" data-ready={ready ? '1' : '0'} data-marker={markerAt} data-view={view}>
    <div class="lgc-map" bind:this={el} role="application" aria-label={t('Map')}></div>
    {#if failed}
        <p class="lgc-map-note lgc-bad" data-testid="map-failed">{t('The map could not be loaded: {error}', {error: failed})}</p>
    {:else if tilesMissing}
        <p class="lgc-map-note" data-testid="map-tiles-missing">{t('The map tiles could not be loaded from {host}. The fields work without the map.', {host: TILE_HOST})}</p>
    {/if}
</div>
