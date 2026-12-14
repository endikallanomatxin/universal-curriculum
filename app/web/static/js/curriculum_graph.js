(function () {
  "use strict";

  const svgNamespace = "http://www.w3.org/2000/svg";

  function initializeCurriculumGraph(root) {
    if (!root || root.curriculumGraphInitialized) return;
    root.curriculumGraphInitialized = true;

    const layout = root.querySelector(".curriculum-graph__layout");
    const svg = root.querySelector(".curriculum-graph__svg");
    const pathLayer = root.querySelector("[data-curriculum-graph-paths]");
    if (!layout || !svg || !pathLayer) return;

    const nodes = new Map();
    let nodeLaneCount = 1;
    root.querySelectorAll("[data-curriculum-node]").forEach(function (item) {
      nodes.set(item.dataset.unitId, item);
      nodeLaneCount = Math.max(nodeLaneCount, (Number(item.dataset.nodeLane) || 0) + 1);
    });
    const edges = Array.from(root.querySelectorAll("[data-curriculum-edge]")).map(function (edge) {
      return {
        prerequisiteID: edge.dataset.prerequisiteId,
        dependentID: edge.dataset.dependentId,
        proposalState: edge.dataset.proposalState || ""
      };
    });
    const boundaries = Array.from(root.querySelectorAll("[data-curriculum-boundary]")).map(function (boundary) {
      return {
        unitID: boundary.dataset.unitId,
        direction: boundary.dataset.direction,
        count: Number(boundary.dataset.count) || 0
      };
    });
    const incoming = new Map();
    const outgoing = new Map();
    edges.forEach(function (edge) {
      if (!incoming.has(edge.dependentID)) incoming.set(edge.dependentID, []);
      if (!outgoing.has(edge.prerequisiteID)) outgoing.set(edge.prerequisiteID, []);
      incoming.get(edge.dependentID).push(edge);
      outgoing.get(edge.prerequisiteID).push(edge);
    });

    let renderedPaths = [];
    let highlightedUnitID = "";
    let frame = 0;
    let optimizedLanes = false;

    function scheduleDraw() {
      window.cancelAnimationFrame(frame);
      frame = window.requestAnimationFrame(draw);
    }

    function draw() {
      if (!root.isConnected || root.clientWidth === 0) return;
      const rem = parseFloat(getComputedStyle(document.documentElement).fontSize) || 16;
      const anchorWidth = (root.clientWidth <= 32 * rem ? 1.1 : 1.2) * rem;
      const preferredLaneSpacing = Math.ceil(anchorWidth + 9);
      const rootStyle = getComputedStyle(root);
      const preferredBoundaryGutter = boundaries.length > 0 ? 22 : 0;
      const row = root.querySelector(".curriculum-graph__row");
      const rowStyle = row ? getComputedStyle(row) : null;
      const item = root.querySelector(".curriculum-graph__item");
      const currentGraphWidth = item ? parseFloat(getComputedStyle(item).gridTemplateColumns) : 0;
      const rowPadding = rowStyle ? Math.max(0, parseFloat(rowStyle.paddingLeft) - currentGraphWidth) + parseFloat(rowStyle.paddingRight) : 72;
      const labelMinimum = parseFloat(rootStyle.getPropertyValue("--curriculum-label-min-width")) * rem || 14 * rem;
      const usableWidth = Math.max(0, root.clientWidth - rowPadding);
      // Reserve readable text first; exceptionally narrow panels share the
      // available width instead of imposing a minimum wider than the panel.
      const fixedGraphWidth = 16 + anchorWidth + 2 * preferredBoundaryGutter;
      const labelWidth = Math.min(labelMinimum, Math.max(0, usableWidth - fixedGraphWidth));
      const graphBudget = Math.max(0, usableWidth - labelWidth);
      const graphWidth = Math.min(graphBudget, fixedGraphWidth + (nodeLaneCount - 1) * preferredLaneSpacing);
      const laneSpacing = nodeLaneCount > 1 ? Math.max(0, graphWidth - fixedGraphWidth) / (nodeLaneCount - 1) : preferredLaneSpacing;
      root.style.setProperty("--curriculum-graph-width", graphWidth + "px");
      root.style.setProperty("--curriculum-lane-spacing", laneSpacing + "px");
      root.style.setProperty("--curriculum-boundary-gutter", preferredBoundaryGutter + "px");

      frame = window.requestAnimationFrame(function () {
        if (!root.isConnected || root.clientWidth === 0) return;
        const layoutBox = layout.getBoundingClientRect();
        svg.setAttribute("viewBox", "0 0 " + layoutBox.width + " " + layoutBox.height);
        svg.setAttribute("width", layoutBox.width);
        svg.setAttribute("height", layoutBox.height);
        renderedPaths = [];

        function anchorPoint(item) {
          const anchor = item.querySelector("[data-curriculum-anchor]");
          if (!anchor) return null;
          const box = anchor.getBoundingClientRect();
          return {
            x: box.left - layoutBox.left + box.width / 2,
            y: box.top - layoutBox.top + box.height / 2,
            width: box.width,
            height: box.height
          };
        }

        const nodePoints = new Map();
        const orderedPoints = [];
        nodes.forEach(function (item, unitID) {
          const point = anchorPoint(item);
          if (!point) return;
          point.row = orderedPoints.length;
          orderedPoints.push(point);
          nodePoints.set(unitID, point);
        });
        const rowSpacing = orderedPoints.length > 1
          ? orderedPoints[1].y - orderedPoints[0].y
          : 48;
        const branchInset = rowSpacing * 0.35;
        const edgeKey = function (edge) {
          return edge.prerequisiteID + ":" + edge.dependentID;
        };
        function hasUsefulSharedSpan(edge) {
          const source = nodePoints.get(edge.prerequisiteID);
          const target = nodePoints.get(edge.dependentID);
          return source && target && target.row - source.row > 3;
        }
        const sourceYs = new Map();
        const targetYs = new Map();
        nodePoints.forEach(function (point, unitID) {
          if (!point) return;
          sourceYs.set(unitID, point.y);
          targetYs.set(unitID, point.y - point.height / 2 - 5);
        });
        const outgoingHubs = new Map();
        const groupedOutgoingEdges = new Set();
        outgoing.forEach(function (sourceEdges, unitID) {
          const groupedEdges = sourceEdges.filter(hasUsefulSharedSpan);
          if (groupedEdges.length < 2) return;
          const sourceY = sourceYs.get(unitID);
          const firstTargetY = Math.min(...groupedEdges.map(function (edge) {
            return targetYs.get(edge.dependentID);
          }));
          outgoingHubs.set(unitID, {
            targets: groupedEdges.map(function (edge) { return nodePoints.get(edge.dependentID); }),
            y: Math.max(sourceY, firstTargetY - branchInset)
          });
          groupedEdges.forEach(function (edge) {
            groupedOutgoingEdges.add(edgeKey(edge));
          });
        });
        const incomingHubs = new Map();
        const groupedIncomingEdges = new Set();
        incoming.forEach(function (targetEdges, unitID) {
          const groupedEdges = targetEdges.filter(hasUsefulSharedSpan);
          if (groupedEdges.length < 2) return;
          const targetY = targetYs.get(unitID);
          const lastSourceY = Math.max(...groupedEdges.map(function (edge) {
            return sourceYs.get(edge.prerequisiteID);
          }));
          incomingHubs.set(unitID, Math.min(targetY, lastSourceY + branchInset));
          groupedEdges.forEach(function (edge) {
            groupedIncomingEdges.add(edgeKey(edge));
          });
        });

        const verticalHandle = 28;
        const minimumX = 4;
        const maximumX = Math.max(minimumX, graphWidth - 4);

        function cubicAt(start, control1, control2, end, t) {
          const u = 1 - t;
          return u * u * u * start + 3 * u * u * t * control1 +
            3 * u * t * t * control2 + t * t * t * end;
        }

        function xAtY(start, control1, control2, end, y) {
          if (y <= start.y) return start.x;
          if (y >= end.y) return end.x;
          if (start.x === end.x) return start.x;
          let lower = 0;
          let upper = 1;
          // Control points stay within the vertical span, so the curve can
          // be located by row without measuring an SVG path in the browser.
          for (let step = 0; step < 12; step += 1) {
            const mid = (lower + upper) / 2;
            if (cubicAt(start.y, control1.y, control2.y, end.y, mid) < y) lower = mid;
            else upper = mid;
          }
          return cubicAt(start.x, control1.x, control2.x, end.x, (lower + upper) / 2);
        }

        function smoothConnection(start, end, startSlope = 0, endSlope = 0) {
          const handle = Math.min(verticalHandle, Math.max(0, end.y - start.y) / 2);
          return [
            { x: start.x + startSlope * handle, y: start.y + handle },
            { x: end.x - endSlope * handle, y: end.y - handle }
          ];
        }

        function waypointSlope(before, point, after) {
          const incoming = (point.x - before.x) / (point.y - before.y);
          const outgoing = (after.x - point.x) / (after.y - point.y);
          if (incoming * outgoing <= 0) return 0;
          return Math.sign(incoming) * Math.min(0.65, Math.abs(incoming), Math.abs(outgoing));
        }

        function quadraticControls(start, end) {
          const controlY = Math.max(start.y, end.y - verticalHandle);
          return [
            { x: start.x + (end.x - start.x) * 2 / 3, y: start.y + (controlY - start.y) * 2 / 3 },
            { x: end.x, y: end.y + (controlY - end.y) * 2 / 3 }
          ];
        }

        function svgPath(segments) {
          const start = segments[0][0];
          let path = "M " + start.x + " " + start.y;
          for (const [, control1, control2, end] of segments) {
            path += " C " + control1.x + " " + control1.y +
              " " + control2.x + " " + control2.y + " " + end.x + " " + end.y;
          }
          return path;
        }

        function startAtNodeRim(start, control1, control2, end) {
          const radius = start.width / 2 + 1;
          let lower = 0;
          let upper = 1;
          for (let step = 0; step < 12; step += 1) {
            const mid = (lower + upper) / 2;
            const x = cubicAt(start.x, control1.x, control2.x, end.x, mid);
            const y = cubicAt(start.y, control1.y, control2.y, end.y, mid);
            if (Math.hypot(x - start.x, y - start.y) < radius) lower = mid;
            else upper = mid;
          }
          const t = upper;
          const interpolate = function (left, right) {
            return { x: left.x + (right.x - left.x) * t, y: left.y + (right.y - left.y) * t };
          };
          // Subdivide the cubic so trimming the origin preserves its shape.
          const middle = interpolate(control1, control2);
          const last = interpolate(control2, end);
          const newControl = interpolate(middle, last);
          const rim = interpolate(interpolate(interpolate(start, control1), middle), newControl);
          return [rim, newControl, last, end];
        }

        function routeSegment(segments, start, control1, control2, end, sourceRow, targetRow) {
          const append = function (from, first, second, to) {
            segments.push(from.width ? startAtNodeRim(from, first, second, to) : [from, first, second, to]);
          };
          const waypoints = [];
          // Each segment is monotone in X and Y. Its X range across a node's
          // vertical extent gives a conservative collision check.
          const minX = Math.min(start.x, end.x);
          const maxX = Math.max(start.x, end.x);
          const xAt = function (y) { return xAtY(start, control1, control2, end, y); };
          for (let row = sourceRow + 1; row < targetRow; row += 1) {
            const node = orderedPoints[row];
            const radius = node.width / 2 + 3;
            const top = node.y - radius;
            const bottom = node.y + radius;
            if (bottom <= start.y) continue;
            if (top >= end.y) break;
            if (node.x + radius < minX || node.x - radius > maxX) continue;
            const topX = xAt(top);
            const bottomX = xAt(bottom);
            if (Math.max(topX, bottomX) < node.x - radius ||
                Math.min(topX, bottomX) > node.x + radius) continue;

            if (node.y <= start.y || node.y >= end.y) continue;

            // A single, wider waypoint lets the curve round the obstacle
            // instead of entering and leaving a vertical clearance segment.
            const clearance = radius + 4;
            const left = node.x - clearance;
            const right = node.x + clearance;
            const centerX = (topX + bottomX) / 2;
            // Keep the detour inside the graph and prefer the closer side.
            const moveLeft = left >= minimumX && (right > maximumX || centerX <= node.x);
            const x = Math.max(minimumX, Math.min(maximumX, moveLeft ? left : right));
            waypoints.push({ x: x, y: node.y });
          }
          if (waypoints.length === 0) {
            append(start, control1, control2, end);
            return;
          }

          let previous = start;
          let slope = 0;
          for (let index = 0; index < waypoints.length; index += 1) {
            const point = waypoints[index];
            const nextSlope = waypointSlope(previous, point, waypoints[index + 1] || end);
            append(previous, ...smoothConnection(previous, point, slope, nextSlope), point);
            previous = point;
            slope = nextSlope;
          }
          append(previous, ...smoothConnection(previous, end, slope), end);
        }

        function buildRoutes() {
          outgoingHubs.forEach(function (hub) {
            hub.x = hub.targets.reduce(function (total, target) { return total + target.x; }, 0) / hub.targets.length;
          });
          return edges.flatMap(function (edge) {
            const source = nodePoints.get(edge.prerequisiteID);
            const target = nodePoints.get(edge.dependentID);
            if (!source || !target) return [];
            const segments = [];
            // Removed dependencies may point upwards. Route top to bottom
            // for obstacle checks, then reverse the curve and its arrow.
            if (source.row > target.row) {
              const top = { x: target.x, y: target.y + target.height / 2 + 5 };
              const bottom = { x: source.x, y: source.y - source.height / 2 };
              const controls = smoothConnection(top, bottom);
              if (source.row === target.row + 1) {
                const offset = top.x > minimumX + 16 ? -16 : 16;
                controls[0].x += offset;
                controls[1].x += offset;
              }
              routeSegment(segments, top, ...controls, bottom, target.row, source.row);
              segments.reverse().forEach(function (segment) { segment.reverse(); });
              return [{ edge: edge, segments: segments }];
            }
            const targetPoint = { x: target.x, y: targetYs.get(edge.dependentID) };
            const key = edgeKey(edge);
            const fromHub = groupedOutgoingEdges.has(key);
            const sourceHub = fromHub ? outgoingHubs.get(edge.prerequisiteID) : source;
            const targetHubY = groupedIncomingEdges.has(key) ? incomingHubs.get(edge.dependentID) : targetPoint.y;
            const append = function (start, controls, end) {
              routeSegment(segments, start, controls[0], controls[1], end, source.row, target.row);
            };
            if (targetHubY - sourceHub.y < branchInset) {
              append(source, quadraticControls(source, targetPoint), targetPoint);
            } else {
              if (fromHub) append(source, quadraticControls(source, sourceHub), sourceHub);
              const targetHub = { x: targetPoint.x, y: targetHubY };
              const controls = fromHub
                ? smoothConnection(sourceHub, targetHub)
                : quadraticControls(sourceHub, targetHub);
              append(sourceHub, controls, targetHub);
              if (targetHub.y < targetPoint.y) append(targetHub, smoothConnection(targetHub, targetPoint), targetPoint);
            }
            return [{ edge: edge, segments: segments }];
          });
        }

        function sampledRoute(route) {
          const points = [route.segments[0][0]];
          for (const [start, control1, control2, end] of route.segments) {
            for (let sample = 1; sample <= 8; sample += 1) {
              const t = sample / 8;
              points.push({
                x: cubicAt(start.x, control1.x, control2.x, end.x, t),
                y: cubicAt(start.y, control1.y, control2.y, end.y, t)
              });
            }
          }
          return points;
        }

        function countRouteCrossings(left, right) {
          let i = 0;
          let j = 0;
          let previousSide = 0;
          let crossings = 0;
          const bottom = Math.min(left[left.length - 1].y, right[right.length - 1].y);
          let y = Math.max(left[0].y, right[0].y);
          const xAt = function (from, to) {
            return from.x + (to.x - from.x) * (y - from.y) / (to.y - from.y);
          };
          while (y < bottom) {
            while (left[i + 1].y <= y) i += 1;
            while (right[j + 1].y <= y) j += 1;
            const separation = xAt(left[i], left[i + 1]) - xAt(right[j], right[j + 1]);
            // A shared trunk or nearly coincident segment is not a crossing.
            if (Math.abs(separation) >= 1) {
              const side = Math.sign(separation);
              if (previousSide && previousSide !== side) crossings += 1;
              previousSide = side;
            }
            y = Math.min(left[i + 1].y, right[j + 1].y);
          }
          return crossings;
        }

        function crossingScore(routes, onCrossing) {
          routes = routes.filter(function (route) { return route.edge.proposalState !== "deleted"; });
          const samples = routes.map(sampledRoute);
          let total = 0;
          for (let i = 0; i < samples.length; i += 1) {
            for (let j = i + 1; j < samples.length; j += 1) {
              const count = countRouteCrossings(samples[i], samples[j]);
              if (count && onCrossing) onCrossing(routes[i].edge, routes[j].edge, count);
              total += count;
            }
          }
          return total;
        }

        function optimizeLaneOrder(routes) {
          const lanes = Array.from({ length: nodeLaneCount }, function () { return []; });
          nodes.forEach(function (item, unitID) {
            const point = nodePoints.get(unitID);
            if (!point) return;
            point.lane = Number(item.dataset.nodeLane) || 0;
            lanes[point.lane].push({ item: item, point: point, x: point.x });
          });
          const traffic = Array(nodeLaneCount).fill(0);
          const baseline = crossingScore(routes, function (left, right, count) {
            for (const edge of [left, right]) {
              traffic[nodePoints.get(edge.prerequisiteID).lane] += count;
              traffic[nodePoints.get(edge.dependentID).lane] += count;
            }
          });
          const improvement = Math.max(2, Math.ceil(baseline * 0.03));
          if (baseline < improvement) return false;
          const candidates = traffic.slice(0, -1).map(function (count, lane) {
            return { lane: lane, weight: count + traffic[lane + 1] };
          }).filter(function (candidate) {
            return candidate.weight > 0 && lanes[candidate.lane].length && lanes[candidate.lane + 1].length;
          }).sort(function (left, right) { return right.weight - left.weight; }).slice(0, 8);

          let bestLane = -1;
          let bestScore = baseline - improvement + 1;
          for (const candidate of candidates) {
            const lane = candidate.lane;
            lanes[lane].forEach(function (node) { node.point.x = node.x - laneSpacing; });
            lanes[lane + 1].forEach(function (node) { node.point.x = node.x + laneSpacing; });
            const score = crossingScore(buildRoutes());
            if (score < bestScore) {
              bestScore = score;
              bestLane = lane;
            }
            for (const node of lanes[lane].concat(lanes[lane + 1])) node.point.x = node.x;
          }
          if (bestLane === -1) return false;
          for (const lane of [bestLane, bestLane + 1]) {
            const nextLane = 2 * bestLane + 1 - lane;
            for (const node of lanes[lane]) {
              node.point.x = node.x + (lane - nextLane) * laneSpacing;
              node.item.dataset.nodeLane = String(nextLane);
              node.item.style.setProperty("--curriculum-node-lane", nextLane);
            }
          }
          return true;
        }

        let routes = buildRoutes();
        if (!optimizedLanes) {
          optimizedLanes = true;
          // Keep the selected order when the pane is resized. Limit the
          // quadratic comparison to graphs with a bounded number of edges.
          if (laneSpacing >= 2 && nodeLaneCount > 2 && nodes.size <= 80 &&
              edges.length <= 160 && optimizeLaneOrder(routes)) {
            routes = buildRoutes();
          }
        }
        const paths = document.createDocumentFragment();
        routes.forEach(function (route) {
          const edge = route.edge;
          const path = document.createElementNS(svgNamespace, "path");
          path.setAttribute("d", svgPath(route.segments));
          const arrowMarker = edge.proposalState
            ? pathLayer.dataset.proposedArrowMarker
            : pathLayer.dataset.arrowMarker;
          path.setAttribute("marker-end", "url(#" + arrowMarker + ")");
          path.classList.add("curriculum-graph__edge");
          if (edge.proposalState) {
            path.classList.add("curriculum-graph__edge--proposed", "is-proposal-" + edge.proposalState);
          }
          paths.appendChild(path);
          renderedPaths.push({ edge: edge, path: path });
        });
        boundaries.forEach(function (boundary) {
          const point = nodePoints.get(boundary.unitID);
          if (!point) return;
          const isPrerequisite = boundary.direction === "prerequisites";
          const nodeEdgeX = point.x + (isPrerequisite ? -point.width / 2 : point.width / 2);
          const outerX = isPrerequisite
            ? 4
            : graphWidth - 4;
          const y = point.y;
          const startX = isPrerequisite ? outerX : nodeEdgeX;
          const endX = isPrerequisite ? nodeEdgeX : outerX;
          const path = document.createElementNS(svgNamespace, "path");
          path.setAttribute("d", "M " + startX + " " + y + " H " + endX);
          path.setAttribute("marker-end", "url(#" + pathLayer.dataset.boundaryArrowMarker + ")");
          path.classList.add("curriculum-graph__edge", "curriculum-graph__edge--boundary");
          paths.appendChild(path);
          const count = document.createElementNS(svgNamespace, "text");
          count.setAttribute("x", isPrerequisite ? outerX + 2 : outerX - 2);
          count.setAttribute("y", y - 9);
          count.setAttribute("text-anchor", isPrerequisite ? "start" : "end");
          count.classList.add("curriculum-graph__boundary-count");
          count.textContent = "+" + boundary.count;
          paths.appendChild(count);
          renderedPaths.push({ boundary: boundary, path: path, count: count });
        });
        pathLayer.replaceChildren(paths);
        applyHighlight(highlightedUnitID);
      });
    }

    function collectRelations(unitID) {
      const nodeDistances = new Map([[unitID, 0]]);
      const edgeDistances = new Map();
      function visit(adjacency, nextKey) {
        const distances = new Map([[unitID, 0]]);
        const pending = [unitID];
        for (let index = 0; index < pending.length; index += 1) {
          const currentID = pending[index];
          const currentDistance = distances.get(currentID);
          (adjacency.get(currentID) || []).forEach(function (edge) {
            const key = edge.prerequisiteID + ":" + edge.dependentID;
            const knownEdgeDistance = edgeDistances.get(key);
            if (knownEdgeDistance === undefined || currentDistance < knownEdgeDistance) {
              edgeDistances.set(key, currentDistance);
            }
            const nextID = edge[nextKey];
            const nextDistance = currentDistance + 1;
            const knownDirectionDistance = distances.get(nextID);
            if (knownDirectionDistance === undefined || nextDistance < knownDirectionDistance) {
              distances.set(nextID, nextDistance);
              pending.push(nextID);
            }
            const knownNodeDistance = nodeDistances.get(nextID);
            if (knownNodeDistance === undefined || nextDistance < knownNodeDistance) {
              nodeDistances.set(nextID, nextDistance);
            }
          });
        }
      }
      visit(incoming, "prerequisiteID");
      visit(outgoing, "dependentID");
      return { nodes: nodeDistances, edges: edgeDistances };
    }

    function applyHighlight(unitID) {
      const selected = unitID && nodes.has(unitID);
      const relations = selected ? collectRelations(unitID) : { nodes: new Map(), edges: new Map() };
      root.classList.toggle("is-filtering", Boolean(selected));
      nodes.forEach(function (item, id) {
        const distance = relations.nodes.get(id);
        item.classList.toggle("is-related", distance !== undefined);
        if (distance === undefined) delete item.dataset.relationDistance;
        else item.dataset.relationDistance = String(Math.min(distance, 4));
      });
      renderedPaths.forEach(function (rendered) {
        if (rendered.boundary) {
          const distance = relations.nodes.get(rendered.boundary.unitID);
          const related = distance !== undefined;
          rendered.path.classList.toggle("is-related", related);
          if (related) rendered.path.dataset.relationDistance = String(Math.min(distance, 4));
          else delete rendered.path.dataset.relationDistance;
          if (rendered.count) {
            rendered.count.classList.toggle("is-related", related);
            if (related) rendered.count.dataset.relationDistance = String(Math.min(distance, 4));
            else delete rendered.count.dataset.relationDistance;
          }
          return;
        }
        const key = rendered.edge.prerequisiteID + ":" + rendered.edge.dependentID;
        const distance = relations.edges.get(key);
        const related = distance !== undefined;
        rendered.path.classList.toggle("is-related", related);
        if (related) rendered.path.dataset.relationDistance = String(Math.min(distance, 4));
        else delete rendered.path.dataset.relationDistance;
        const arrowMarker = related
          ? pathLayer.dataset.highlightedArrowMarker
          : rendered.edge.proposalState
            ? pathLayer.dataset.proposedArrowMarker
            : pathLayer.dataset.arrowMarker;
        rendered.path.setAttribute("marker-end", "url(#" + arrowMarker + ")");
      });
    }

    root.addEventListener("mouseover", function (event) {
      const item = event.target.closest("[data-curriculum-node]");
      if (!item) return;
      const previousItem = event.relatedTarget && event.relatedTarget.closest ?
        event.relatedTarget.closest("[data-curriculum-node]") : null;
      if (previousItem === item) return;
      highlightedUnitID = item.dataset.unitId;
      applyHighlight(highlightedUnitID);
    });
    root.addEventListener("mouseout", function (event) {
      const item = event.target.closest("[data-curriculum-node]");
      if (!item) return;
      const nextItem = event.relatedTarget && event.relatedTarget.closest ?
        event.relatedTarget.closest("[data-curriculum-node]") : null;
      if (nextItem === item) return;
      highlightedUnitID = "";
      applyHighlight("");
    });
    root.addEventListener("focusin", function (event) {
      const item = event.target.closest("[data-curriculum-node]");
      if (!item) return;
      highlightedUnitID = item.dataset.unitId;
      applyHighlight(highlightedUnitID);
    });
    root.addEventListener("focusout", function () {
      window.requestAnimationFrame(function () {
        if (!root.contains(document.activeElement)) {
          highlightedUnitID = "";
          applyHighlight("");
        }
      });
    });
    root.addEventListener("keydown", function (event) {
      if (event.key !== "Escape") return;
      highlightedUnitID = "";
      applyHighlight("");
      if (document.activeElement && document.activeElement.blur) document.activeElement.blur();
    });

    if (window.ResizeObserver) new ResizeObserver(scheduleDraw).observe(root);
    else window.addEventListener("resize", scheduleDraw);
    scheduleDraw();
  }

  function initializeCurriculumGraphs(root) {
    if (root.matches && root.matches("[data-curriculum-graph]")) initializeCurriculumGraph(root);
    root.querySelectorAll("[data-curriculum-graph]").forEach(initializeCurriculumGraph);
  }

  document.addEventListener("DOMContentLoaded", function () { initializeCurriculumGraphs(document); });
  document.addEventListener("htmx:load", function (event) {
    initializeCurriculumGraphs(event.detail.elt || document);
  });
  document.addEventListener("htmx:configRequest", function (event) {
    const trigger = event.detail.elt;
    const explorer = trigger && trigger.closest && trigger.closest("#curriculum-explorer");
    const graph = explorer && explorer.querySelector("[data-curriculum-graph]");
    if (!graph || graph.classList.contains("curriculum-graph--large")) return;
    const nodes = Array.from(graph.querySelectorAll("[data-curriculum-node]"));
    event.detail.parameters.layout_order = nodes.map(function (node) {
      return node.dataset.unitId;
    }).join(",");
    event.detail.parameters.layout_lanes = nodes.map(function (node) {
      return node.dataset.unitId + ":" + (Number(node.dataset.nodeLane) || 0);
    }).join(",");
  });
})();
