// Copyright © 2026 Prabhjot Singh Sethi, All Rights reserved
// Author: Prabhjot Singh Sethi <prabhjot.sethi@gmail.com>

package server

import (
	"context"
	"log"
	"net"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/go-core-stack/core/errors"
	"github.com/go-core-stack/location-services/api"
	"github.com/go-core-stack/location-services/pkg/ipinfo"
	"github.com/go-core-stack/location-services/pkg/table"
)

var (
	// Cache Timeout
	CacheTimeOut = int64(86400)

	// Timeout for individual database operations, ensuring a stalled
	// database does not block the request indefinitely
	DBTimeout = 2 * time.Second
)

type IpLocationServer struct {
	api.UnimplementedIpLocationServer
	ipInfoClient *ipinfo.IPInfoClient
	ipLocTable   *table.IpLocationTable
}

func (s *IpLocationServer) GetLocation(ctx context.Context, req *api.LocationReq) (*api.LocationResp, error) {
	if s.ipInfoClient == nil {
		return nil, status.Errorf(codes.Internal, "Server not initialized properly")
	}

	if req.Ip == "" {
		return nil, status.Errorf(codes.InvalidArgument, "IP address is required")
	}

	// parse the IP to validate it and to use its normalized form as key
	// ensuring different representations of the same IP share cache entry
	ipEntry := net.ParseIP(req.Ip)
	if ipEntry == nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid IP address: %s", req.Ip)
	}
	ip := ipEntry.String()

	ipKey := &table.IpKey{
		Ip: ip,
	}

	now := time.Now().Unix()
	var resp *api.LocationResp
	findCtx, findCancel := context.WithTimeout(ctx, DBTimeout)
	entry, err := s.ipLocTable.Find(findCtx, ipKey)
	findCancel()
	if err != nil && !errors.IsNotFound(err) {
		log.Printf("failed to find ip location entry for IP %s: %s", ip, err)
	}
	if err != nil || entry == nil || entry.Location == nil || (entry.Updated+CacheTimeOut < now) {
		log.Printf("performing request for IP: %s", ip)
		data, err := s.ipInfoClient.GetIPInfo(ctx, ip)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "failed to get IP info: %v", err)
		}

		resp = &api.LocationResp{
			Latitude:  data.Latitude,
			Longitude: data.Longitude,
			Country:   data.Country,
			Region:    data.Region,
			City:      data.City,
			Postal:    data.Postal,
		}

		update := &table.IpLocationEntry{
			Key:     ipKey,
			Updated: now,
			Location: &table.LocationInfo{
				Latitude:  data.Latitude,
				Longitude: data.Longitude,
				Country:   data.Country,
				Region:    data.Region,
				City:      data.City,
				Postal:    data.Postal,
			},
		}
		locateCtx, locateCancel := context.WithTimeout(ctx, DBTimeout)
		err = s.ipLocTable.Locate(locateCtx, update.Key, update)
		locateCancel()
		if err != nil {
			log.Printf("failed to locate ip location entry: %s", err)
		}
	} else {
		resp = &api.LocationResp{
			Latitude:  entry.Location.Latitude,
			Longitude: entry.Location.Longitude,
			Country:   entry.Location.Country,
			Region:    entry.Location.Region,
			City:      entry.Location.City,
			Postal:    entry.Location.Postal,
		}
	}
	return resp, nil
}

func NewIpLocationServer() *IpLocationServer {
	ipLocTable, err := table.GetIpLocationTable()
	if err != nil {
		log.Panicf("failed to get ip location table: %s", err)
	}
	return &IpLocationServer{
		ipInfoClient: ipinfo.NewClient(),
		ipLocTable:   ipLocTable,
	}
}
